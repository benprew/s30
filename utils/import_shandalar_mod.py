"""Convert a classic Shandalar (.rar or .zip) campaign mod into an S30 mod directory."""

from __future__ import annotations

import argparse
import io
import json
import re
import subprocess
import tomllib
import zipfile
from pathlib import Path

import zstandard as zstd
from PIL import Image

REPO_ROOT = Path(__file__).resolve().parent.parent
ASSETS_DIR = REPO_ROOT / "assets"

# Maps Advstrings.txt @CREATURENAMES entries whose wording differs slightly from
# the vanilla rogue TOML name.
CREATURE_NAME_ALIASES: dict[str, str] = {
    "VampireLord": "Vampire Lord",
    "Greater Lich": "Azaar - Lichlord",
    "Sea Dragon": "Sea Drake",
    "Beastmaster": "Beast Master",
    "Goblin Lord": "Goblin Warlord",
    "Hydra": "Crag Hydra",
    "Dragon Lord": "Kzzy'n - The Dragon Lord",
    "Tusk Guardian": "Guardian of the Tusk",
}

# Maps Main Folder Pics filenames (case-insensitive) to S30 asset paths.
MAIN_PIC_MAP: dict[str, str] = {
    "title.png": "art/screens/start/Title.pic.png",
    "menu2.png": "art/screens/start/Menu2.pic.png",
    "menu2-norm.png": "art/screens/start/Menu2-Norm.pic.png",
    "menu2-hi.png": "art/screens/start/Menu2-Hi.pic.png",
    "menu3.png": "art/screens/start/Menu3.pic.png",
    "menu3-but1.png": "art/screens/start/Menu3-But1.pic.png",
    "menu3but.png": "art/screens/start/Menu3but.pic.png",
    "city.png": "art/screens/city/City.png",
    "village.png": "art/screens/city/Village.png",
    "wiseman3.png": "art/screens/city/Wiseman3.pic.png",
    "winbak01.pic.png": "art/screens/duel_win/Winbak01.pic.png",
    "losedul2.pic.png": "art/screens/duel_ante/Losedul2.pic.png",
    "0281.png": "art/screens/rand_encounter/0281.pic.png",
    "0333.png": "art/screens/rand_encounter/0333.pic.png",
    "0335.png": "art/screens/rand_encounter/0335.pic.png",
    "0364.png": "art/screens/rand_encounter/0364.pic.png",
    "0569.png": "art/screens/rand_encounter/0569.pic.png",
    "0737.png": "art/screens/rand_encounter/0737.pic.png",
    "0873.png": "art/screens/rand_encounter/0873.pic.png",
}

TRANSPARENT_BLACK_ASSETS: set[str] = {
    "art/screens/start/Menu2-Norm.pic.png",
    "art/screens/start/Menu2-Hi.pic.png",
    "art/screens/start/Menu3-But1.pic.png",
    "art/screens/start/Menu3but.pic.png",
}

# Face indices in @CREATURENAMES for the five colored castle wizards.
WIZARD_FACE_INDICES: dict[str, int] = {
    "black": 7,
    "white": 14,
    "blue": 21,
    "green": 28,
    "red": 35,
}

# Order of @CITYNAME_MANACASTLE entries in classic Shandalar AdvStrings.txt.
MANACASTLE_COLOR_ORDER: tuple[str, ...] = ("black", "blue", "green", "red", "white")

# Maps classic Shandalar.ini [Sets] display names to Scryfall set codes.
SHANDALAR_SET_CODES: dict[str, str] = {
    "alpha": "lea",
    "beta": "leb",
    "unlimited": "2ed",
    "arabian nights": "arn",
    "antiquities": "atq",
    "revised": "3ed",
    "legends": "leg",
    "the dark": "drk",
    "fallen empires": "fem",
    "fourth edition": "4ed",
    "ice age": "ice",
    "homelands": "hml",
    "alliances": "all",
    "mirage": "mir",
    "visions": "vis",
    "fifth edition": "5ed",
    "portal": "por",
    "weatherlight": "wth",
    "tempest": "tmp",
    "stronghold": "sth",
    "exodus": "exo",
    "urza's saga": "usg",
    "urza's legacy": "ulg",
    "classic sixth edition": "6ed",
    "urza's destiny": "uds",
    "mercadian masques": "mmq",
    "nemesis": "nem",
    "prophecy": "pcy",
    "invasion": "inv",
    "planeshift": "pls",
    "apocalypse": "apc",
    "odyssey": "ody",
    "torment": "tor",
    "judgment": "jud",
    "onslaught": "ons",
    "legions": "lgn",
    "scourge": "scg",
}


class ArchiveReader:
    """Read entries from a .rar (via bsdtar) or .zip archive."""

    def __init__(self, archive_path: Path) -> None:
        self.archive_path = archive_path
        self._zip: zipfile.ZipFile | None = None
        if archive_path.suffix.lower() == ".zip":
            self._zip = zipfile.ZipFile(archive_path, "r")
            self.entries = self._zip.namelist()
        else:
            out = subprocess.check_output(
                ["bsdtar", "-tf", str(archive_path)],
                text=True,
            )
            self.entries = out.splitlines()
        self._lower_map: dict[str, str] = {e.lower(): e for e in self.entries}

    def find_case_insensitive(self, name: str) -> str | None:
        return self._lower_map.get(name.lower())

    def read_bytes(self, entry: str) -> bytes:
        if self._zip is not None:
            return self._zip.read(entry)
        return subprocess.check_output(
            ["bsdtar", "-xOf", str(self.archive_path), entry],
        )

    def read_text(self, entry: str) -> str:
        raw = self.read_bytes(entry)
        try:
            text = raw.decode("utf-8")
        except UnicodeDecodeError:
            text = raw.decode("cp1252", errors="replace")
        return text.replace("\r\n", "\n").replace("\xa0", " ")

    def close(self) -> None:
        if self._zip is not None:
            self._zip.close()


def parse_advstrings_section(text: str, section: str) -> list[str]:
    """Extract a counted @SECTION list from AdvStrings.txt."""
    lines = text.splitlines()
    for i, line in enumerate(lines):
        if line.strip().lower() == section.lower():
            count = int(lines[i + 1].strip())
            return [lines[i + 2 + j].strip() for j in range(count)]
    return []


def parse_ini_sections(text: str) -> dict[str, list[str]]:
    """Parse non-comment lines per [Section] in Shandalar.ini."""
    sections: dict[str, list[str]] = {}
    current = ""
    for raw_line in text.splitlines():
        line = raw_line.strip()
        if not line or line.startswith(";"):
            continue
        if line.startswith("[") and line.endswith("]"):
            current = line[1:-1].strip().lower()
            sections.setdefault(current, [])
            continue
        if current:
            sections[current].append(line)
    return sections


def load_known_s30_cards() -> set[str]:
    """Load all card names from assets/card_info/scryfall_cards.json.zst."""
    zst_path = ASSETS_DIR / "card_info" / "scryfall_cards.json.zst"
    dctx = zstd.ZstdDecompressor()
    with zst_path.open("rb") as fh, dctx.stream_reader(fh) as reader:
        data = json.loads(reader.read().decode("utf-8"))
    return {entry["CardName"] for entry in data if "CardName" in entry}


def key_black_transparent(img: Image.Image) -> Image.Image:
    """Convert pure black pixels to transparent alpha for start-screen buttons."""
    rgba = img.convert("RGBA")
    pixels = rgba.load()
    assert pixels is not None
    w, h = rgba.size
    for y in range(h):
        for x in range(w):
            px = pixels[x, y]
            if isinstance(px, tuple) and px[:3] == (0, 0, 0) and px[3] > 0:
                pixels[x, y] = (0, 0, 0, 0)
    return rgba


def save_optimized_png(
    img: Image.Image,
    dst: Path,
    *,
    preserve_alpha: bool = False,
) -> None:
    """Write a compact PNG and quantize opaque images to 256 colors."""
    dst.parent.mkdir(parents=True, exist_ok=True)
    if preserve_alpha:
        img.convert("RGBA").save(dst, format="PNG", optimize=True)
        return
    # Convert palette images with transparency through RGBA to avoid Pillow warnings.
    if img.mode == "P" and "transparency" in img.info:
        img = img.convert("RGBA")
    rgb = img.convert("RGB")
    quantized = rgb.quantize(colors=256, method=Image.Quantize.MEDIANCUT)
    quantized.save(dst, format="PNG", optimize=True)


def toml_string(value: str) -> str:
    return json.dumps(value, ensure_ascii=False)


def toml_string_list(values: list[str], indent: str = "") -> str:
    if not values:
        return "[]"
    lines = ["["]
    for item in values:
        lines.append(f"{indent}  {toml_string(item)},")
    lines.append(f"{indent}]")
    return "\n".join(lines)


def import_main_pics(archive: ArchiveReader, out_dir: Path) -> int:
    """Import start, city, wiseman, duel win/lose, and random encounter PNGs."""
    count = 0
    for entry in archive.entries:
        lower = entry.lower()
        if not lower.startswith("main folder pics/"):
            continue
        fname = lower.split("/", 1)[1]
        target_rel = MAIN_PIC_MAP.get(fname)
        if target_rel is None:
            continue
        raw = archive.read_bytes(entry)
        img = Image.open(io.BytesIO(raw))
        preserve_alpha = target_rel in TRANSPARENT_BLACK_ASSETS
        if preserve_alpha:
            img = key_black_transparent(img)
        save_optimized_png(img, out_dir / target_rel, preserve_alpha=preserve_alpha)
        count += 1
    return count


def import_duelart(archive: ArchiveReader, out_dir: Path) -> int:
    """Convert Duelart/*.bmp files to PNGs sized to match S30's duel assets."""
    duel_dir = ASSETS_DIR / "art" / "screens" / "duel"
    base_lookup: dict[str, Path] = {}
    for p in duel_dir.glob("*.pic.png"):
        stem = p.name[:-8].lower()  # strip ".pic.png"
        base_lookup[stem] = p

    count = 0
    for entry in archive.entries:
        lower = entry.lower()
        if not lower.startswith("duelart/") or not lower.endswith(".bmp"):
            continue
        stem = lower.split("/", 1)[1][:-4]
        base_path = base_lookup.get(stem)
        if base_path is None:
            continue

        with Image.open(base_path) as base_img:
            target_size = base_img.size

        raw = archive.read_bytes(entry)
        img = Image.open(io.BytesIO(raw))
        if img.size != target_size:
            img = img.resize(target_size, Image.Resampling.LANCZOS)

        dst = out_dir / "art" / "screens" / "duel" / base_path.name
        save_optimized_png(img, dst)
        count += 1
    return count


def load_vanilla_rogues() -> dict[str, tuple[Path, dict[str, object]]]:
    """Load vanilla rogue TOMLs keyed by display name."""
    rogues: dict[str, tuple[Path, dict[str, object]]] = {}
    for path in sorted((ASSETS_DIR / "configs" / "rogues").glob("*.toml")):
        with path.open("rb") as fh:
            data = tomllib.load(fh)
        rogues[str(data["name"])] = (path, data)
    return rogues


def replace_rogue_name(toml_text: str, new_name: str) -> str:
    """Replace only the top-level name field while keeping all other keys."""
    updated, count = re.subn(
        r"^name\s*=\s*.*$",
        f"name = {toml_string(new_name)}",
        toml_text,
        count=1,
        flags=re.MULTILINE,
    )
    if count != 1:
        raise ValueError(f"Expected one name field in rogue TOML, found {count}")
    return updated


def import_faces_and_rogues(
    archive: ArchiveReader,
    out_dir: Path,
    jam_creatures: list[str],
) -> tuple[int, int]:
    """Import enemy portraits from Faces/ and re-themed rogue TOML configs."""
    base_adv = (ASSETS_DIR / "text" / "Advstrings.txt").read_text(
        encoding="cp1252", errors="replace"
    )
    base_creatures = parse_advstrings_section(base_adv, "@CREATURENAMES")
    vanilla_rogues = load_vanilla_rogues()

    face_entries: dict[int, str] = {}
    for entry in archive.entries:
        m = re.match(r"^faces/(\d+)\.png$", entry.lower())
        if m:
            face_entries[int(m.group(1))] = entry

    faces_written = 0
    rogues_written = 0
    rogues_dir = out_dir / "configs" / "rogues"
    rogues_dir.mkdir(parents=True, exist_ok=True)

    for idx in range(1, min(len(base_creatures), len(jam_creatures), 56)):
        base_name = CREATURE_NAME_ALIASES.get(base_creatures[idx], base_creatures[idx])
        jam_name = jam_creatures[idx]
        if base_name not in vanilla_rogues:
            continue
        vanilla_path, vanilla_data = vanilla_rogues[base_name]
        face_filename = str(vanilla_data["face"])

        # Classic 278x170 Shandalar face sheets place the portrait in the left half.
        if idx in face_entries:
            raw = archive.read_bytes(face_entries[idx])
            img = Image.open(io.BytesIO(raw))
            w, h = img.size
            if w >= 260:
                img = img.crop((0, 0, w // 2, h))
            if img.size != (138, 170):
                img = img.resize((138, 170), Image.Resampling.LANCZOS)
            save_optimized_png(img, out_dir / "art" / "rogues" / face_filename)
            faces_written += 1

        raw_toml = vanilla_path.read_text(encoding="utf-8")
        (rogues_dir / vanilla_path.name).write_text(
            replace_rogue_name(raw_toml, jam_name),
            encoding="utf-8",
        )
        rogues_written += 1

    return faces_written, rogues_written


def analyze_dck_cards(
    archive: ArchiveReader, known_cards: set[str]
) -> tuple[int, set[str], set[str]]:
    """Inspect .dck decks and return deck count, found cards, and missing cards."""
    deck_count = 0
    all_cards: set[str] = set()
    for entry in archive.entries:
        if not entry.lower().endswith(".dck"):
            continue
        deck_count += 1
        for line in archive.read_text(entry).splitlines():
            m = re.match(r"^\.\d+\s+\d+\s+(.+?)\s*$", line)
            if m:
                all_cards.add(m.group(1))
    found = all_cards & known_cards
    missing = all_cards - known_cards
    return deck_count, found, missing


def parse_enabled_sets(ini_sections: dict[str, list[str]]) -> list[str]:
    """Return Scryfall set codes enabled in Shandalar.ini [Sets]."""
    enabled: list[str] = []
    for line in ini_sections.get("sets", []):
        if "=" not in line:
            continue
        set_name, action = (part.strip().lower() for part in line.split("=", 1))
        if action != "enable":
            continue
        code = SHANDALAR_SET_CODES.get(set_name)
        if code and code not in enabled:
            enabled.append(code)
    return enabled


def write_world_toml(
    out_dir: Path,
    world_name: str,
    adv_text: str,
    jam_creatures: list[str],
    include_sets: list[str] | None = None,
) -> None:
    """Build configs/world.toml from AdvStrings.txt."""
    prefixes = parse_advstrings_section(adv_text, "@CITYNAMES_FIRSTHALF")
    postfixes = parse_advstrings_section(adv_text, "@CITYNAMES_SECONDHALF")
    dungeons = parse_advstrings_section(adv_text, "@DUNGEON_NAMES")
    manacastles = parse_advstrings_section(adv_text, "@CITYNAME_MANACASTLE")

    castle_names: dict[str, str] = {}
    for color_name, castle_name in zip(
        MANACASTLE_COLOR_ORDER, manacastles, strict=False
    ):
        castle_names[color_name] = castle_name

    # @DUNGEON_NAMES starts with the five mana castles; keep only non-castle names.
    castle_name_set = set(castle_names.values())
    dungeons = [name for name in dungeons if name not in castle_name_set]

    final_boss = jam_creatures[55] if len(jam_creatures) > 55 else "Arzakon"

    lines = [
        f"world_name = {toml_string(world_name)}",
        f"final_boss = {toml_string(final_boss)}",
        "",
    ]
    for color_name in ("white", "blue", "black", "red", "green"):
        wizard_idx = WIZARD_FACE_INDICES[color_name]
        wizard_name = jam_creatures[wizard_idx]
        castle_name = castle_names.get(color_name, f"{color_name.title()} Castle")
        lines.extend(
            [
                f"[castles.{color_name}]",
                f"name = {toml_string(castle_name)}",
                f"rogue = {toml_string(wizard_name)}",
                "",
            ]
        )

    lines.extend(
        [
            "[cities]",
            f"prefixes = {toml_string_list(prefixes)}",
            f"postfixes = {toml_string_list(postfixes)}",
            "",
            "[dungeons]",
            f"names = {toml_string_list(dungeons)}",
            "",
            "[rules]",
            "player_life_bonus = 0",
            "ai_life_bonus = 0",
            "",
        ]
    )
    if include_sets:
        lines.extend(
            [
                "[cards]",
                f"include_sets = {toml_string_list(include_sets)}",
                "",
            ]
        )
    dst = out_dir / "configs" / "world.toml"
    dst.parent.mkdir(parents=True, exist_ok=True)
    dst.write_text("\n".join(lines), encoding="utf-8")


def write_manifest(
    out_dir: Path,
    *,
    mod_id: str,
    name: str,
    version: str,
    author: str,
    description: str,
    ini_sections: dict[str, list[str]],
    known_cards: set[str],
) -> None:
    """Write mod.toml with overlay rules and Shandalar.ini card dispositions."""

    def filter_cards(section: str) -> list[str]:
        found = sorted({c for c in ini_sections.get(section, []) if c in known_cards})
        return found

    enable = filter_cards("enable")
    nosale = filter_cards("nosale")
    nochoose = filter_cards("nochoose")
    disable = filter_cards("disable")
    dungeon_treasure = filter_cards("dungeontreasure")

    # Preserve cards that appear in dungeon_treasure from being shadowed by disable.
    treasure_set = set(dungeon_treasure)
    disable = [c for c in disable if c not in treasure_set]

    lines = [
        f"id = {toml_string(mod_id)}",
        f"name = {toml_string(name)}",
        f"version = {toml_string(version)}",
        f"author = {toml_string(author)}",
        f"description = {toml_string(description)}",
        'preview_image = "art/screens/start/Title.pic.png"',
        "",
        "[overlay]",
        'replace_dirs = ["configs/rogues"]',
        "",
        "[cards]",
        f"enable = {toml_string_list(enable)}",
        f"nosale = {toml_string_list(nosale)}",
        f"nochoose = {toml_string_list(nochoose)}",
        f"disable = {toml_string_list(disable)}",
        f"dungeon_treasure = {toml_string_list(dungeon_treasure)}",
        "",
    ]
    (out_dir / "mod.toml").write_text("\n".join(lines), encoding="utf-8")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "archive", type=Path, help="Path to classic Shandalar .rar or .zip mod"
    )
    parser.add_argument(
        "--output", type=Path, required=True, help="Output S30 mod directory"
    )
    parser.add_argument(
        "--id", required=True, help="Mod manifest slug ID (e.g. jamuraa)"
    )
    parser.add_argument("--name", required=True, help="Display name (e.g. Jamuraa)")
    parser.add_argument("--version", default="1.0.0", help="Mod version")
    parser.add_argument(
        "--author", default="Classic Shandalar Community", help="Mod author"
    )
    parser.add_argument(
        "--description",
        default="Campaign conversion imported from a classic Shandalar archive.",
        help="Mod description",
    )
    parser.add_argument(
        "--world-name",
        default="",
        help="Plane name for world.toml (defaults to --name)",
    )
    parser.add_argument(
        "--mode",
        choices=("theme", "full"),
        default="theme",
        help=(
            "'theme' keeps S30 playable decks with mod names/art/lore; "
            "'full' also reports .dck deck cards"
        ),
    )
    args = parser.parse_args()

    archive = ArchiveReader(args.archive)
    try:
        args.output.mkdir(parents=True, exist_ok=True)
        known_cards = load_known_s30_cards()

        adv_entry = archive.find_case_insensitive("AdvStrings.txt")
        if adv_entry is None:
            raise SystemExit("Archive is missing AdvStrings.txt")
        adv_text = archive.read_text(adv_entry)
        jam_creatures = parse_advstrings_section(adv_text, "@CREATURENAMES")

        blocks_entry = archive.find_case_insensitive("ADVblocks.txt")
        if blocks_entry is not None:
            blocks_dst = args.output / "text" / "Advblocks.txt"
            blocks_dst.parent.mkdir(parents=True, exist_ok=True)
            blocks_dst.write_text(archive.read_text(blocks_entry), encoding="utf-8")

        ini_sections: dict[str, list[str]] = {}
        ini_entry = archive.find_case_insensitive("Shandalar.ini")
        if ini_entry is not None:
            ini_sections = parse_ini_sections(archive.read_text(ini_entry))

        main_pics = import_main_pics(archive, args.output)
        duel_pics = import_duelart(archive, args.output)
        faces_count, rogues_count = import_faces_and_rogues(
            archive,
            args.output,
            jam_creatures,
        )

        world_name = args.world_name or args.name
        include_sets = parse_enabled_sets(ini_sections)
        write_world_toml(
            args.output,
            world_name,
            adv_text,
            jam_creatures,
            include_sets=include_sets,
        )
        write_manifest(
            args.output,
            mod_id=args.id,
            name=args.name,
            version=args.version,
            author=args.author,
            description=args.description,
            ini_sections=ini_sections,
            known_cards=known_cards,
        )

        print(
            f"Imported {args.name} into {args.output}: "
            f"{main_pics} screen pics, {duel_pics} duel textures, "
            f"{faces_count} portraits, {rogues_count} rogue configs."
        )
        if args.mode == "full":
            deck_count, found, missing = analyze_dck_cards(archive, known_cards)
            print(
                f"Deck report: {deck_count} .dck files, "
                f"{len(found)} cards in S30, {len(missing)} missing from S30."
            )
    finally:
        archive.close()


if __name__ == "__main__":
    main()
