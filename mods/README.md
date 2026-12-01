# Built-In Mods

Place a subdirectory containing a `mod.toml` manifest here to ship a built-in mod
across all platforms (Desktop, WebAssembly, Android, and iOS).

Each built-in mod directory follows the same layout as external `.zip` mods and
mirrors paths under `assets/`:

```text
mods/
└── my-mod/
    ├── mod.toml
    ├── art/
    ├── audio/
    ├── card_info/
    ├── configs/
    ├── fonts/
    └── text/
```
