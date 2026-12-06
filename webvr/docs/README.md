# WebXR Quest 1 Planning

## Appearance pipeline

Palette colors are preliminary visual tests, not confirmed accurate. Model 009's see-through issue was resolved with opaque DoubleSide palette materials.

Private prepared assets and generated appearance files must remain outside Git. `webvr/extract_viewer_appearance.py` reads prepared `world/index.json` (including Go JSON field casing and base64 `[]byte` palettes), extracts model triangle mappings and local RGB6 palettes, validates full triangle coverage, and writes ignored files under `webvr/viewer/local/`.

Each generated palette file now combines its RGB6 table with the model mapping table; the viewer selects the active model's ranges and applies that palette. Failed appearance loads leave the neutral/prior model visible and report the failure rather than hiding the aircraft.

## Next

1. Regenerate local files with `--force` and copy prepared GLBs into the viewer folder.
2. Verify colors on desktop and Quest across each model and available palette.
3. Keep source and derived data private and untracked; confirm that `009.appearance.json` is removed locally before commit.
