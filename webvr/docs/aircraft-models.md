# Confirmed Aircraft Models

This table comes from a successful inventory run against a locally prepared, loose GoShip asset directory. It maps the eight selectable aircraft IDs to their prepared source model IDs and GLB files.

| Aircraft ID | Aircraft name | Model ID | Source geometry name | Prepared GLB |
|---:|---|---:|---|---|
| 0 | APACHE | 9 | AH-64A Apache | `world/models/009.glb` |
| 1 | LONGBOW APACHE | 122 | AH-64C Longbow Apache | `world/models/122.glb` |
| 2 | SUPER COBRA | 123 | AH-1W SuperCobra | `world/models/123.glb` |
| 3 | DEFENDER | 138 | AH-6 Defender | `world/models/138.glb` |
| 4 | KIOWA | 59 | OH-58D Kiowa Warrior | `world/models/059.glb` |
| 5 | BLACKHAWK | 58 | UH-60K/L Blackhawk | `world/models/058.glb` |
| 6 | COMANCHE GUNSHIP | 139 | AH-66 Comanche | `world/models/139.glb` |
| 7 | COMANCHE SCOUT | 139 | AH-66 Comanche | `world/models/139.glb` |

## Important details

- Aircraft ID is not the prepared model ID.
- The mapping is read from each aircraft's 252-byte SHHD definition: byte 2 is the model ID.
- IDs 6 and 7 share the same base model 139. They may differ in equipment, presentation, or runtime state rather than base geometry.
- The inventory script verifies that every referenced GLB exists in the loose prepared directory.
- These paths identify derived prepared geometry. Original game assets and their converted derivatives should not be redistributed without separate legal and licensing review.

## Suggested V1 test order

1. Apache model 9
2. Kiowa model 59 or Blackhawk model 58
3. Defender model 138
4. Cobra model 123
5. Longbow Apache model 122
6. Comanche model 139

The Apache or Kiowa is a good first desktop/Quest viewer candidate because it gives a recognizable helicopter silhouette before the prototype adds terrain and HUD content.
