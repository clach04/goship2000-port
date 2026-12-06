# WebXR Quest 1 Planning

## Goal

Create a stereoscopic native-3D WebXR flight experience for Meta Quest 1.

V1 uses GPU geometry in WebGL2 rather than reproducing the existing CPU-rendered 320x200 presentation. The initial visual direction is solid or lightly shaded geometry, no cockpit or textures, a small terrain patch, and simple controls.

The Go-side flight simulation remains authoritative. The browser/Quest side owns the XR session, headset poses, per-eye cameras, input, GPU resources, meshes, and presentation state.

## Appearance milestone

Private appearance files may now be supplied through `webvr/viewer/local/` and a private `appearance-manifest.json`. The viewer uses no tracked palette JSON, GLB appearance JSON, or private palette values. It exposes Neutral plus locally discovered palette names and falls back safely when private data is missing or invalid.

Palette materials are opaque and `DoubleSide` in the viewer. A palette remains preliminary until visually confirmed.

## Controller and desktop plan

- Desktop: independent Model and Palette dropdowns.
- Quest: left grip opens model selection; right grip opens palette selection.
- The right and left thumbsticks navigate their respective menus.
- Trigger loads a model or applies a palette.
- Other controller bindings remain unchanged.

## Next implementation

1. Supply locally generated appearance carriers and palettes for models 009, 058, 059, 122, 123, 138, and 139. Keep all private files outside Git.
2. For model 139, verify whether gunship/scout use the same base color mapping or require separate runtime carriers.
3. Extend visual testing across each private time-of-day palette and compare desktop with Quest.
4. Retain exact triangle coverage checks and reject private carriers that overlap or do not cover the full GLB triangle stream.
