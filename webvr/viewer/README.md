# WebXR Viewer

Assets processing:

  1. `gs2000 prepare` on original data files to create loose prepared extract (not .g2pak), example; `gs2000.exe prepare -input original -output "\path\to\loose-prepared-assets"`
  2. `extract_viewer_appearance.py` on loose prepared files to create (test helicopter) glb and json palette, into viewer directory

Model and palette files are private local runtime data. The extractor writes them to ignored `webvr/viewer/local/`. It emits palette documents containing RGB6 plus model-specific triangle mappings; the viewer uses the selected model's mapping with the selected palette.

Run `python3 webvr/extract_viewer_appearance.py /path/to/loose-prepared-assets --force`, then copy the corresponding seven GLBs into `webvr/viewer/`. Serve the directory over HTTP on desktop; Quest WebXR needs a secure origin. Generated JSON and GLBs must not be committed.

If appearance loading fails, the model remains visible with its prior/neutral materials and the status panel reports the reason. Palette materials are opaque and DoubleSide. Palette accuracy remains preliminary.

Desktop: use Model and Palette dropdowns. Quest: left grip opens model selection; right grip opens palette selection; use the corresponding stick to navigate and trigger to load/apply.
