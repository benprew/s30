"""Hybrid DistilBERT + mechanics + Scryfall playability card tier ranker."""

from __future__ import annotations

import argparse
import gzip
import json
import math
import os
import pickle
import re
import tomllib
from pathlib import Path
from typing import Any

import numpy as np
import torch
from scipy.stats import kendalltau, spearmanr
from sklearn.decomposition import PCA
from sklearn.ensemble import ExtraTreesRegressor, GradientBoostingRegressor
from sklearn.model_selection import StratifiedKFold
from sklearn.preprocessing import StandardScaler
from transformers import AutoModel, AutoTokenizer

try:
    from utils.train_card_classifier import TIER_ORDER, TIER_SCORES
except ImportError:
    from train_card_classifier import TIER_ORDER, TIER_SCORES  # type: ignore[no-redef]

ASSETS = Path(__file__).resolve().parent.parent / "assets"
DEFAULT_TIERS_PATH = ASSETS / "configs" / "card_tiers.toml"
DEFAULT_SCRYFALL_PATH = ASSETS / "card_info" / "scryfall_cards.json"
DEFAULT_OUTPUT_DIR = "./mtg-ranker"
DEFAULT_MODEL_NAME = "distilbert-base-uncased"
MAX_LENGTH = 128
PCA_COMPONENTS = 32

# Set types that indicate constructed or eternal staple reprints.
ETERNAL_REPRINT_TYPES: set[str] = {
    "masters",
    "commander",
    "draft_innovation",
    "box",
    "spellbook",
    "from_the_vault",
    "masterpiece",
}

# Target proportions for newly tiered expansion pools (keeps Tier S rare).
EXPANSION_TIER_PROPORTIONS: dict[str, float] = {
    "s": 0.012,
    "a": 0.060,
    "b": 0.115,
    "c": 0.213,
    "d": 0.310,
    "f": 0.290,
}

WORD_NUMBERS: dict[str, float] = {
    "a": 1.0,
    "one": 1.0,
    "two": 2.0,
    "three": 3.0,
    "four": 4.0,
    "five": 5.0,
    "seven": 7.0,
    "x": 3.0,
}

RARITY_RANK: dict[str, int] = {
    "common": 0,
    "uncommon": 1,
    "rare": 2,
    "mythic": 3,
}

device = torch.device(
    "cuda"
    if torch.cuda.is_available()
    else "mps"
    if torch.backends.mps.is_available()
    else "cpu"
)


def load_card_tiers(path: Path | str) -> dict[str, str]:
    """Load card name to tier mappings from card_tiers.toml."""
    with open(path, "rb") as fh:
        tiers = tomllib.load(fh)
    name_to_tier: dict[str, str] = {}
    for tier_name in TIER_ORDER:
        for card_name in tiers.get(tier_name, []):
            name_to_tier[card_name] = tier_name
    return name_to_tier


def tier_index(tier_name: str) -> int:
    try:
        return TIER_ORDER.index(tier_name)
    except ValueError:
        return len(TIER_ORDER) - 1


def card_to_text(card: dict[str, Any]) -> str:
    """Build text input without CardName so the encoder cannot memorize names."""
    parts = [
        f"Cost: {card.get('ManaCost') or 'None'}",
        f"Type: {card.get('TypeLine') or ''}",
    ]
    if card.get("Power") is not None:
        parts.append(f"P/T: {card['Power']}/{card['Toughness']}")
    if card.get("Keywords"):
        parts.append(f"Keywords: {', '.join(card['Keywords'])}")
    if card.get("Text"):
        name = str(card.get("CardName") or "")
        text = (
            str(card["Text"]).replace(name, "CARDNAME") if name else str(card["Text"])
        )
        parts.append(f"Text: {text}")
    return " | ".join(parts)


def parse_mana_cost_stats(mana_cost: str) -> tuple[float, float, float, float]:
    """Return (cmc, colored_pips, distinct_colors, has_x) for a mana cost string."""
    if not mana_cost:
        return 0.0, 0.0, 0.0, 0.0
    generic = 0.0
    colored = 0.0
    has_x = 0.0
    colors: set[str] = set()
    for sym in re.findall(r"\{([^}]+)\}", mana_cost):
        if sym == "X":
            has_x = 1.0
        elif sym.isdigit():
            generic += float(sym)
        elif sym in ("W", "U", "B", "R", "G"):
            colored += 1.0
            colors.add(sym)
    return generic + colored, colored, float(len(colors)), has_x


def extract_mechanics_features(card: dict[str, Any]) -> list[float]:
    """Extract regex-based MTG mechanics features directly from card text and stats."""
    cmc, colored, num_colors, has_x = parse_mana_cost_stats(card.get("ManaCost") or "")
    tl = (card.get("TypeLine") or "").lower()
    txt = (card.get("Text") or "").lower()
    kws = {k.lower() for k in (card.get("Keywords") or [])}

    is_creature = float("creature" in tl or "summon" in tl)
    is_land = float("land" in tl)
    is_instant = float("instant" in tl)
    is_sorcery = float("sorcery" in tl)
    is_enchant = float("enchantment" in tl)
    is_artifact = float("artifact" in tl)

    p_str = str(card.get("Power") or "")
    t_str = str(card.get("Toughness") or "")
    p = float(p_str) if p_str.isdigit() else 0.0
    t = float(t_str) if t_str.isdigit() else 0.0
    eff_cmc = max(cmc, 1.0)

    draw_amt = 0.0
    if "draw a card" in txt:
        draw_amt = 1.0
    else:
        draw_m = re.search(r"draw (\w+) cards?", txt)
        if draw_m:
            word = draw_m.group(1)
            draw_amt = float(word) if word.isdigit() else WORD_NUMBERS.get(word, 2.0)
        elif "look at the top" in txt and "into your hand" in txt:
            draw_amt = 1.5

    dmg_amt = 0.0
    dmg_m = re.search(r"deals? (\w+) damage", txt)
    if dmg_m:
        word = dmg_m.group(1)
        dmg_amt = float(word) if word.isdigit() else (4.0 if word == "x" else 0.0)

    adds_multi_mana = float(
        bool(
            re.search(r"add \{[cwubrg]\}\{[cwubrg]\}|add three mana|add two mana", txt)
        )
    )
    adds_mana = float(bool(re.search(r"add \{|add one mana", txt)))
    fast_mana = float((adds_mana or adds_multi_mana) and cmc <= 2 and not is_land)
    multi_mana_land = float(is_land and adds_multi_mana)
    dual_land = float(
        is_land and len(re.findall(r"plains|island|swamp|mountain|forest", tl)) >= 2
    )
    land_destroy = float(bool(re.search(r"destroy target (nonbasic )?land", txt)))
    tutor = float(
        bool(re.search(r"search your library for a", txt)) and "basic land" not in txt
    )
    ramp = float(bool(re.search(r"search your library for a basic land", txt)))
    reanimate = float(
        bool(
            re.search(
                r"(put|return) target creature card from .* graveyard "
                r"(onto|to) the battlefield",
                txt,
            )
        )
    )
    removal = float(
        bool(re.search(r"destroy target|exile target|sacrifices a creature", txt))
    )
    board_wipe = float(bool(re.search(r"destroy all|exile all", txt)))
    counterspell = float(bool(re.search(r"counter target", txt)))
    extra_turn = float("extra turn" in txt)
    discard_opp = float(bool(re.search(r"target (player|opponent) discards", txt)))
    repeatable_engine = float(bool(re.search(r": ", txt)) and not is_land)
    buyback = float("buyback" in kws or "buyback" in txt)
    shadow = float("shadow" in kws or "shadow" in txt)
    flanking = float("flanking" in kws or "flanking" in txt)
    flying = float("flying" in kws or "flying" in txt)
    haste = float("haste" in kws or "haste" in txt)
    protection = float("protection" in txt)
    etb = float("when" in txt and "enters" in txt)

    return [
        cmc,
        colored,
        num_colors,
        has_x,
        is_creature,
        is_land,
        is_instant,
        is_sorcery,
        is_enchant,
        is_artifact,
        p,
        t,
        (p + t) / eff_cmc if is_creature else 0.0,
        draw_amt,
        draw_amt / eff_cmc,
        dmg_amt,
        dmg_amt / eff_cmc,
        adds_mana,
        adds_multi_mana,
        fast_mana,
        multi_mana_land,
        dual_land,
        land_destroy,
        tutor,
        tutor / eff_cmc,
        ramp,
        reanimate,
        removal,
        removal / eff_cmc,
        board_wipe,
        counterspell,
        extra_turn,
        discard_opp,
        repeatable_engine,
        buyback,
        shadow,
        flanking,
        flying,
        haste,
        protection,
        etb,
        float(card.get("VintageRestricted", False)),
    ]


def load_bulk_playability_meta(
    bulk_path: Path | str,
    target_names: set[str],
) -> dict[str, dict[str, Any]]:
    """Aggregate universal playability metadata from a Scryfall bulk archive."""
    meta: dict[str, dict[str, Any]] = {}
    path_str = str(bulk_path)
    opener = gzip.open if path_str.lower().endswith(".gz") else open

    with opener(path_str, "rt", encoding="utf-8") as fh:
        for line in fh:
            if not line.strip():
                continue
            raw = json.loads(line)
            if raw.get("lang", "en") != "en":
                continue
            name = str(raw.get("name", ""))
            if name not in target_names:
                continue

            entry = meta.setdefault(
                name,
                {
                    "eternal_reprints": set(),
                    "all_reprints": set(),
                    "min_price": None,
                    "max_price": None,
                    "edhrec_rank": None,
                    "penny_rank": None,
                    "banned_count": 0,
                    "restricted_count": 0,
                    "reserved": False,
                    "rarity_max": 0,
                },
            )
            set_code = str(raw.get("set", "")).lower()
            set_type = str(raw.get("set_type", "")).lower()
            if set_code:
                entry["all_reprints"].add(set_code)
                if set_type in ETERNAL_REPRINT_TYPES:
                    entry["eternal_reprints"].add(set_code)

            if raw.get("reserved"):
                entry["reserved"] = True
            if raw.get("edhrec_rank") is not None:
                cur = entry["edhrec_rank"]
                rank = int(raw["edhrec_rank"])
                entry["edhrec_rank"] = rank if cur is None else min(cur, rank)
            if raw.get("penny_rank") is not None:
                cur = entry["penny_rank"]
                rank = int(raw["penny_rank"])
                entry["penny_rank"] = rank if cur is None else min(cur, rank)

            prices = raw.get("prices") or {}
            price_str = prices.get("usd") or prices.get("eur")
            if price_str:
                try:
                    price = float(price_str)
                    if price > 0:
                        cur_min = entry["min_price"]
                        cur_max = entry["max_price"]
                        entry["min_price"] = (
                            price if cur_min is None else min(cur_min, price)
                        )
                        entry["max_price"] = (
                            price if cur_max is None else max(cur_max, price)
                        )
                except ValueError:
                    pass

            rar_val = RARITY_RANK.get(str(raw.get("rarity", "")).lower(), 0)
            entry["rarity_max"] = max(entry["rarity_max"], rar_val)

            legalities = raw.get("legalities") or {}
            banned = sum(
                1
                for fmt in ("legacy", "vintage", "commander", "premodern", "pauper")
                if legalities.get(fmt) == "banned"
            )
            restricted = int(legalities.get("vintage") == "restricted")
            entry["banned_count"] = max(entry["banned_count"], banned)
            entry["restricted_count"] = max(entry["restricted_count"], restricted)

    return meta


def extract_playability_features(
    card: dict[str, Any],
    meta: dict[str, Any] | None,
) -> list[float]:
    """Convert Scryfall playability metadata or card fallbacks into features."""
    if meta is None:
        price = 0.1
        if card.get("PriceUSD"):
            try:
                price = max(float(card["PriceUSD"]), 0.01)
            except ValueError:
                price = 0.1
        reprints = min(len(card.get("Artworks") or []), 8)
        rar_val = RARITY_RANK.get(str(card.get("Rarity", "")).lower(), 0)
        restricted = float(card.get("VintageRestricted", False))
        return [
            0.0,
            math.log1p(reprints),
            0.0,
            0.0,
            0.0,
            math.log1p(price),
            math.log1p(price),
            0.0,
            restricted,
            0.0,
            float(rar_val),
        ]

    eternal_rep = min(len(meta["eternal_reprints"]), 12)
    all_rep = min(len(meta["all_reprints"]), 8)
    edh = meta["edhrec_rank"]
    edh_signal = max(0.0, 11.0 - math.log(edh + 1.0)) if edh is not None else 0.0
    penny = meta["penny_rank"]
    is_penny_legal = float(penny is not None)
    penny_unplayed = float(penny is not None and penny > 3000)
    min_p = float(meta["min_price"] or 0.1)
    max_p = float(meta["max_price"] or 0.1)
    return [
        math.log1p(eternal_rep),
        math.log1p(all_rep),
        edh_signal,
        is_penny_legal,
        penny_unplayed,
        math.log1p(min_p),
        math.log1p(max_p),
        float(meta["banned_count"]),
        float(meta["restricted_count"]),
        float(meta["reserved"]),
        float(meta["rarity_max"]),
    ]


def compute_frozen_embeddings(
    cards: list[dict[str, Any]],
    model_name: str,
) -> np.ndarray:
    """Compute frozen mean-pooled DistilBERT embeddings without card names."""
    tokenizer = AutoTokenizer.from_pretrained(model_name)
    assert tokenizer is not None
    encoder = AutoModel.from_pretrained(model_name).to(device)
    encoder.eval()

    texts = [card_to_text(card) for card in cards]
    embs: list[np.ndarray] = []
    with torch.no_grad():
        for start in range(0, len(texts), 64):
            batch = tokenizer(
                texts[start : start + 64],
                truncation=True,
                padding=True,
                max_length=MAX_LENGTH,
                return_tensors="pt",
            )
            input_ids = batch["input_ids"].to(device)
            attention_mask = batch["attention_mask"].to(device)
            out = encoder(input_ids=input_ids, attention_mask=attention_mask)
            mask = attention_mask.unsqueeze(-1).float()
            pooled = (out.last_hidden_state * mask).sum(dim=1) / mask.sum(dim=1).clamp(
                min=1.0
            )
            embs.append(pooled.cpu().numpy())
    return np.vstack(embs)


def calibrate_tiers_by_proportions(
    scores: np.ndarray,
    proportions: dict[str, float],
) -> list[str]:
    """Assign S/A/B/C/D/F tiers matching the target tier proportions."""
    if len(scores) == 0:
        return []
    cutoffs: list[tuple[str, float]] = []
    cum = 1.0
    for tier_name in TIER_ORDER[:-1]:
        cum -= proportions[tier_name]
        cutoffs.append((tier_name, float(np.quantile(scores, max(0.0, cum)))))

    out: list[str] = []
    for score in scores:
        assigned = "f"
        for tier_name, thresh in cutoffs:
            if score >= thresh:
                assigned = tier_name
                break
        out.append(assigned)
    return out


def load_unique_non_basic_cards(scryfall_path: Path | str) -> list[dict[str, Any]]:
    """Load unique non-basic cards from scryfall_cards.json."""
    with open(scryfall_path, encoding="utf-8") as fh:
        all_cards = json.load(fh)
    unique: list[dict[str, Any]] = []
    seen: set[str] = set()
    for card in all_cards:
        name = str(card.get("CardName") or "")
        if not name or name in seen:
            continue
        if "Basic Land" in str(card.get("TypeLine") or ""):
            continue
        seen.add(name)
        unique.append(card)
    return unique


def card_in_sets(card: dict[str, Any], target_sets: set[str]) -> bool:
    """Report whether any printing of card belongs to target_sets."""
    if not target_sets:
        return True
    artworks = card.get("Artworks") or []
    if artworks:
        return any(str(a.get("SetID", "")).lower() in target_sets for a in artworks)
    return str(card.get("SetID", "")).lower() in target_sets


def train(
    model_name: str = DEFAULT_MODEL_NAME,
    output_dir: str = DEFAULT_OUTPUT_DIR,
    scryfall_path: Path | str = DEFAULT_SCRYFALL_PATH,
    tiers_path: Path | str = DEFAULT_TIERS_PATH,
    bulk_scryfall_path: Path | str = "",
) -> None:
    """Train the frozen-BERT + mechanics + playability ensemble with 5-fold CV."""
    os.environ.setdefault("PYTORCH_ENABLE_MPS_FALLBACK", "1")
    cards = load_unique_non_basic_cards(scryfall_path)
    name_to_tier = load_card_tiers(tiers_path)

    labeled_cards = [c for c in cards if c["CardName"] in name_to_tier]
    if not labeled_cards:
        raise ValueError(f"No labeled cards found matching {tiers_path}")
    tier_labels = [name_to_tier[c["CardName"]] for c in labeled_cards]
    y = np.array([TIER_SCORES[t] for t in tier_labels], dtype=np.float32)

    print(
        f"Loaded {len(labeled_cards)} labeled cards from {Path(tiers_path).name} "
        f"(out of {len(cards)} non-basic cards)."
    )

    print(f"Computing frozen {model_name} embeddings on {device}...")
    embs = compute_frozen_embeddings(labeled_cards, model_name)
    pca = PCA(n_components=min(PCA_COMPONENTS, embs.shape[0] - 1), random_state=42)
    embs_pca = pca.fit_transform(embs)

    mech = np.array(
        [extract_mechanics_features(c) for c in labeled_cards], dtype=np.float32
    )
    meta_map: dict[str, dict[str, Any]] = {}
    if bulk_scryfall_path:
        print(f"Extracting Scryfall playability metadata from {bulk_scryfall_path}...")
        meta_map = load_bulk_playability_meta(
            bulk_scryfall_path,
            {c["CardName"] for c in labeled_cards},
        )
    play = np.array(
        [
            extract_playability_features(c, meta_map.get(c["CardName"]))
            for c in labeled_cards
        ],
        dtype=np.float32,
    )

    scaler_emb = StandardScaler().fit(embs_pca)
    scaler_mech = StandardScaler().fit(mech)
    scaler_play = StandardScaler().fit(play)
    X = np.hstack(
        [
            scaler_emb.transform(embs_pca),
            scaler_mech.transform(mech),
            scaler_play.transform(play),
        ]
    )

    tier_counts = {t: tier_labels.count(t) for t in TIER_ORDER}
    weights = np.array(
        [1.0 / math.sqrt(max(tier_counts[t], 1)) for t in tier_labels], dtype=np.float32
    )
    train_proportions = {t: tier_counts[t] / len(tier_labels) for t in TIER_ORDER}

    skf = StratifiedKFold(n_splits=5, shuffle=True, random_state=42)
    oof_preds = np.zeros(len(labeled_cards), dtype=np.float64)
    for tr, va in skf.split(X, tier_labels):
        gb = GradientBoostingRegressor(
            n_estimators=150,
            max_depth=3,
            learning_rate=0.05,
            subsample=0.8,
            random_state=42,
        )
        gb.fit(X[tr], y[tr], sample_weight=weights[tr])
        et = ExtraTreesRegressor(
            n_estimators=300,
            min_samples_leaf=3,
            random_state=42,
        )
        et.fit(X[tr], y[tr], sample_weight=weights[tr])
        oof_preds[va] = 0.5 * gb.predict(X[va]) + 0.5 * et.predict(X[va])

    rho, _ = spearmanr(oof_preds, y)
    tau, _ = kendalltau(oof_preds, y)
    mae = float(np.mean(np.abs(oof_preds - y)))
    oof_tiers = calibrate_tiers_by_proportions(oof_preds, train_proportions)
    exact_acc = (
        sum(p == t for p, t in zip(oof_tiers, tier_labels)) / len(tier_labels) * 100.0
    )
    pm1_acc = (
        sum(
            abs(tier_index(p) - tier_index(t)) <= 1
            for p, t in zip(oof_tiers, tier_labels)
        )
        / len(tier_labels)
        * 100.0
    )
    print(
        f"5-Fold Stratified CV: Spearman={rho:.3f} | Kendall={tau:.3f} | "
        f"MAE={mae:.1f} | Exact={exact_acc:.1f}% | ±1 Tier={pm1_acc:.1f}%"
    )

    gb_full = GradientBoostingRegressor(
        n_estimators=150,
        max_depth=3,
        learning_rate=0.05,
        subsample=0.8,
        random_state=42,
    )
    gb_full.fit(X, y, sample_weight=weights)
    et_full = ExtraTreesRegressor(
        n_estimators=300,
        min_samples_leaf=3,
        random_state=42,
    )
    et_full.fit(X, y, sample_weight=weights)

    out_path = Path(output_dir)
    out_path.mkdir(parents=True, exist_ok=True)
    bundle = {
        "model_name": model_name,
        "pca": pca,
        "scaler_emb": scaler_emb,
        "scaler_mech": scaler_mech,
        "scaler_play": scaler_play,
        "gb_model": gb_full,
        "et_model": et_full,
        "train_proportions": train_proportions,
        "used_bulk_meta": bool(bulk_scryfall_path),
    }
    with (out_path / "ranker_bundle.pkl").open("wb") as fh:
        pickle.dump(bundle, fh)
    print(f"Saved trained ranker bundle to {out_path / 'ranker_bundle.pkl'}")


def write_merged_tiers_toml(
    base_tiers_path: Path | str,
    dst_path: Path | str,
    new_assignments: dict[str, str],
) -> None:
    """Merge new card tiers into card_tiers.toml without altering existing labels."""
    with open(base_tiers_path, "rb") as fh:
        existing = tomllib.load(fh)

    merged: dict[str, set[str]] = {t: set(existing.get(t, [])) for t in TIER_ORDER}
    already_labeled = {name for names in merged.values() for name in names}

    added = 0
    for card_name, tier_name in new_assignments.items():
        if card_name in already_labeled:
            continue
        merged[tier_name].add(card_name)
        added += 1

    lines: list[str] = []
    for tier_name in TIER_ORDER:
        lines.append(f"{tier_name} = [")
        for card_name in sorted(merged[tier_name]):
            lines.append(f"  {json.dumps(card_name, ensure_ascii=False)},")
        lines.append("]")
        lines.append("")

    dst = Path(dst_path)
    dst.parent.mkdir(parents=True, exist_ok=True)
    dst.write_text("\n".join(lines), encoding="utf-8")
    print(
        f"Wrote {dst} ({added} new cards merged with {len(already_labeled)} existing)."
    )


def predict_and_evaluate(
    output_dir: str = DEFAULT_OUTPUT_DIR,
    scryfall_path: Path | str = DEFAULT_SCRYFALL_PATH,
    tiers_path: Path | str = DEFAULT_TIERS_PATH,
    bulk_scryfall_path: Path | str = "",
    target_sets_csv: str = "",
    output_file: str = "",
    update_tiers_path: str = "",
) -> None:
    """Predict tiers for cards and optionally merge unranked cards into TOML."""
    bundle_path = Path(output_dir) / "ranker_bundle.pkl"
    with bundle_path.open("rb") as fh:
        bundle = pickle.load(fh)

    cards = load_unique_non_basic_cards(scryfall_path)
    name_to_tier = load_card_tiers(tiers_path)
    target_sets = {s.strip().lower() for s in target_sets_csv.split(",") if s.strip()}

    # Filter to labeled cards plus any card belonging to target_sets.
    selected = [
        c
        for c in cards
        if c["CardName"] in name_to_tier or card_in_sets(c, target_sets)
    ]

    print(f"Scoring {len(selected)} non-basic cards on {device}...")
    embs = compute_frozen_embeddings(selected, bundle["model_name"])
    embs_pca = bundle["pca"].transform(embs)
    mech = np.array([extract_mechanics_features(c) for c in selected], dtype=np.float32)

    meta_map: dict[str, dict[str, Any]] = {}
    if bulk_scryfall_path:
        print(f"Extracting Scryfall playability metadata from {bulk_scryfall_path}...")
        meta_map = load_bulk_playability_meta(
            bulk_scryfall_path,
            {c["CardName"] for c in selected},
        )
    play = np.array(
        [
            extract_playability_features(c, meta_map.get(c["CardName"]))
            for c in selected
        ],
        dtype=np.float32,
    )

    X = np.hstack(
        [
            bundle["scaler_emb"].transform(embs_pca),
            bundle["scaler_mech"].transform(mech),
            bundle["scaler_play"].transform(play),
        ]
    )
    scores = 0.5 * bundle["gb_model"].predict(X) + 0.5 * bundle["et_model"].predict(X)

    # Calibrate labeled and unlabeled pools separately to preserve power curves.
    labeled_indices = [
        i for i, c in enumerate(selected) if c["CardName"] in name_to_tier
    ]
    unlabeled_indices = [
        i for i, c in enumerate(selected) if c["CardName"] not in name_to_tier
    ]

    pred_tiers = [""] * len(selected)
    if labeled_indices:
        lab_tiers = calibrate_tiers_by_proportions(
            scores[labeled_indices], bundle["train_proportions"]
        )
        for idx, tier_name in zip(labeled_indices, lab_tiers):
            pred_tiers[idx] = tier_name
    if unlabeled_indices:
        unlab_tiers = calibrate_tiers_by_proportions(
            scores[unlabeled_indices], EXPANSION_TIER_PROPORTIONS
        )
        for idx, tier_name in zip(unlabeled_indices, unlab_tiers):
            pred_tiers[idx] = tier_name

    records = [
        {
            "name": c["CardName"],
            "score": round(float(scores[i]), 1),
            "pred_tier": pred_tiers[i],
            "true_tier": name_to_tier.get(c["CardName"], ""),
            "type_line": c.get("TypeLine", ""),
        }
        for i, c in enumerate(selected)
    ]
    records.sort(key=lambda r: r["score"], reverse=True)

    unranked = [r for r in records if not r["true_tier"]]
    counts = {t: sum(1 for r in unranked if r["pred_tier"] == t) for t in TIER_ORDER}
    print(f"Predicted tiers for {len(unranked)} new cards: {counts}")
    print("\nTop 20 newly tiered cards:")
    for rec in unranked[:20]:
        print(f"  {rec['name']:30s} {rec['score']:6.1f}  {rec['pred_tier']}")

    if output_file:
        with open(output_file, "w", encoding="utf-8") as fh:
            fh.write("rank\tcard_name\tscore\tpredicted_tier\ttrue_tier\ttype_line\n")
            for rank, rec in enumerate(records, 1):
                fh.write(
                    f"{rank}\t{rec['name']}\t{rec['score']:.1f}\t{rec['pred_tier']}\t"
                    f"{rec['true_tier']}\t{rec['type_line']}\n"
                )
        print(f"Saved predictions for {len(records)} cards to {output_file}")

    if update_tiers_path:
        new_map: dict[str, str] = {
            str(r["name"]): str(r["pred_tier"]) for r in unranked
        }
        write_merged_tiers_toml(tiers_path, update_tiers_path, new_map)


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--mode", choices=["train", "predict"], default="train")
    parser.add_argument("--model", default=DEFAULT_MODEL_NAME)
    parser.add_argument("--output-dir", default=DEFAULT_OUTPUT_DIR)
    parser.add_argument("--scryfall", default=str(DEFAULT_SCRYFALL_PATH))
    parser.add_argument(
        "--bulk-scryfall",
        default="",
        help=(
            "Optional Scryfall default-cards.jsonl(.gz) for "
            "EDHREC/reprint/legality signals"
        ),
    )
    parser.add_argument("--tiers", default=str(DEFAULT_TIERS_PATH))
    parser.add_argument(
        "--sets",
        default="",
        help="Optional comma-separated set codes to score in predict mode",
    )
    parser.add_argument("--output", default="", help="Optional TSV output path")
    parser.add_argument(
        "--update-tiers",
        default="",
        help="Optional TOML path to write merged ground-truth + newly predicted tiers",
    )
    args = parser.parse_args()

    if args.mode == "train":
        train(
            model_name=args.model,
            output_dir=args.output_dir,
            scryfall_path=args.scryfall,
            tiers_path=args.tiers,
            bulk_scryfall_path=args.bulk_scryfall,
        )
    else:
        predict_and_evaluate(
            output_dir=args.output_dir,
            scryfall_path=args.scryfall,
            tiers_path=args.tiers,
            bulk_scryfall_path=args.bulk_scryfall,
            target_sets_csv=args.sets,
            output_file=args.output,
            update_tiers_path=args.update_tiers,
        )


if __name__ == "__main__":
    main()
