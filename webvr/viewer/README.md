# WebXR Viewer

Private appearance data is produced from your locally prepared assets. The extractor writes model-specific triangle mappings and separate selected-palette runtime files in ignored `webvr/viewer/local/`. The viewer combines the chosen model mapping and selected palette before changing mesh materials.

If a color load fails, the model remains visible with the neutral material and the status panel reports the error. Palette files must contain `palette_rgb6_base64`; model mapping files must contain `model` and `primitives`. Palette accuracy is still preliminary.

From the repository root:

```bash
python3 webvr/extract_viewer_appearance.py /path/to/loose-prepared-assets --force
python3 -m unittest webvr/tests/test_extract_viewer_appearance.py
node --test webvr/viewer/appearance-ranges.test.mjs
```

Serve `webvr/viewer` with HTTP for desktop; use HTTPS/trusted secure origin for Quest WebXR. Copy the seven local prepared GLBs into the viewer folder; do not commit GLBs or generated JSON.
