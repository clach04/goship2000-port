# WebXR Quest 1 Planning

## Goal

Create a stereoscopic native-3D WebXR flight experience for Meta Quest 1.

V1 uses GPU geometry in WebGL2 rather than reproducing the existing CPU-rendered 320x200 presentation. The initial visual direction is solid or lightly shaded geometry, no cockpit or textures, a small terrain patch, and simple controls.

The Go-side flight simulation remains authoritative. The browser/Quest side owns the XR session, headset poses, per-eye cameras, input, GPU resources, meshes, and presentation state.

## Appearance milestone

Model 009 now has a prepared appearance carrier for testing source-indexed colors. The generated carrier maps each source primitive's `glb_triangle_range` to an interpreted material:

- equal 16-bit bytes, such as `0x6868`, map the low byte through the GULFDAY palette
- unresolved, destination-match, and live-memory fill words remain diagnostic
- the current diagnostic treatment is explicit in the output and should not be mistaken for a canonical source recolor

The initial GULFDAY colors look like a positive improvement in desktop and Quest viewing, but their accuracy is not confirmed. The 009 GLB remains geometry-only. The original sidecar primitive metadata is retained separately and is intended for use by the browser renderer, not copied into the GLB as guessed material values.

## Rendering observation and investigation

In desktop and VR/Quest viewing, model 009 may look see-through from behind: cockpit-cover colors are visible through/inside the helicopter. Palette materials are opaque; the current palette `MeshBasicMaterial`s use Three.js's default front-side rendering, whereas the neutral diagnostic material is DoubleSide. This points first to back-face culling, inconsistent face winding, or overlapping/interior source surfaces—not palette alpha—and the diagnostic's DoubleSide behavior can mask the distinction.

Triangle coverage is guarded at load time: the appearance ranges must start at triangle zero, be contiguous without overlap, and cover the full GLB index-buffer triangle count. The current sidecar has 74 ranges ending at triangle 127 (128 triangles total) and no `two_sided` values. The source schema does retain a `TwoSided` flag on geometry groups, but the original metadata and GLB needed to audit model 009's actual flags and winding are not present in this repository snapshot. Therefore neither the winding defect nor source sidedness can be confirmed from the checked-in carrier alone.

A targeted renderer path is now in place: an optional boolean `two_sided` on each appearance primitive selects a DoubleSide palette material only for that mapped range. Omitted flags remain front-sided; diagnostic materials remain DoubleSide. This avoids changing all materials and allows the source metadata to drive only intentionally two-sided faces. Browser-free tests cover the range mapping, opt-in behavior, and exact coverage guard (`cd webvr/viewer && node --test appearance-ranges.test.mjs`). The checked-in sidecar does not yet exercise a true source flag, so the visual fix is pending regeneration/enrichment from the original metadata and confirmation on desktop and Quest.

## Next implementation

1. Join source `TwoSided` group flags to each `glb_triangle_range` when generating `009.appearance.json`; do not infer them from color or from a visual guess.
2. Compare front- and back-face behavior from behind and inside, and inspect GLB triangle winding/normals against the source geometry before deciding whether any one-sided source faces need winding correction.
3. Re-test the flagged-only DoubleSide variant in desktop and Quest. Keep unconfirmed palette accuracy labeled preliminary.
4. Extend the palette/appearance test to assert the regenerated carrier's exact 128-triangle coverage and source sidedness once the local source metadata is available.
