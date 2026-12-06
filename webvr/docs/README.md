# WebXR Quest 1 Planning

## Goal

Create a stereoscopic native-3D WebXR flight experience for Meta Quest 1.

V1 uses GPU geometry in WebGL2 rather than reproducing the existing CPU-rendered 320x200 presentation. The initial visual direction is solid or lightly shaded geometry, no cockpit or textures, a small vector HUD, and headset tracking that does not steer the aircraft simulation.

The Go-side flight simulation remains authoritative. The browser/Quest side owns the XR session, headset poses, per-eye cameras, input, GPU resources, meshes, and presentation state.

## Appearance milestone

Model 009 now has a prepared appearance carrier for testing source-indexed colors. The generated carrier maps each source primitive's `glb_triangle_range` to an interpreted material:

- equal 16-bit bytes, such as `0x6868`, map the low byte through the GULFDAY palette
- unresolved, destination-match, and live-memory fill words remain diagnostic
- the current diagnostic treatment is explicit in the output and should not be mistaken for a canonical source recolor

The 009 GLB remains geometry-only. The original sidecar primitive metadata is retained separately and is intended for use by the browser renderer, not copied into the GLB as guessed material values.

## Next implementation

Load `009.appearance.json` beside the GLB, split the GLB mesh into per-triangle groups, apply the corresponding palette-derived solid materials, and add a model-loading regression check for triangle-range coverage.
