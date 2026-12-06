#!/usr/bin/env python3
"""Build local WebXR appearance JSON from a prepared GoShip asset directory.

All output is derived private runtime data. The default destination is ignored
by Git; do not commit generated files or original source assets.
"""
from __future__ import annotations

import argparse
import base64
import binascii
import json
import struct
import sys
from pathlib import Path
from typing import Any

MODEL_IDS = (9, 58, 59, 122, 123, 138, 139)


def read_json(path: Path) -> dict[str, Any]:
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, UnicodeError, json.JSONDecodeError) as exc:
        raise ValueError(f"cannot read {path}: {exc}") from exc
    if not isinstance(value, dict):
        raise ValueError(f"expected JSON object in {path}")
    return value


def get(obj: dict[str, Any], go_name: str, tagged_name: str | None = None) -> Any:
    """Accept Go's default exported JSON field names and explicit JSON tags."""
    for key in (tagged_name, go_name, go_name[:1].lower() + go_name[1:]):
        if key and key in obj:
            return obj[key]
    return None


def decode_rgb6(value: Any, label: str) -> bytes:
    # encoding/json marshals Go []byte as base64 text.
    if not isinstance(value, str):
        raise ValueError(f"{label} must be a base64-encoded Go []byte")
    try:
        data = base64.b64decode(value, validate=True)
    except (ValueError, binascii.Error) as exc:
        raise ValueError(f"{label} contains invalid base64: {exc}") from exc
    if len(data) != 768:
        raise ValueError(f"{label} has {len(data)} bytes; expected 768 RGB6 bytes")
    if any(component > 63 for component in data):
        raise ValueError(f"{label} contains a component outside RGB6 range 0..63")
    return data


def triangles_in_glb(path: Path) -> int:
    raw = path.read_bytes()
    if len(raw) < 20 or raw[:4] != b"glTF" or struct.unpack_from("<I", raw, 4)[0] != 2 or struct.unpack_from("<I", raw, 8)[0] != len(raw):
        raise ValueError(f"invalid GLB2 header/length: {path}")
    offset = 12
    document = None
    while offset < len(raw):
        if offset + 8 > len(raw):
            raise ValueError(f"truncated GLB chunk: {path}")
        size = struct.unpack_from("<I", raw, offset)[0]
        kind = raw[offset + 4:offset + 8]
        offset += 8
        if size % 4 or size > len(raw) - offset:
            raise ValueError(f"invalid GLB chunk bounds: {path}")
        if kind == b"JSON":
            if document is not None:
                raise ValueError(f"duplicate GLB JSON chunk: {path}")
            document = json.loads(raw[offset:offset + size].decode("utf-8").rstrip(" \t\r\n\0"))
        offset += size
    if not isinstance(document, dict):
        raise ValueError(f"missing GLB JSON chunk: {path}")
    accessors = document.get("accessors", [])
    total = 0
    for mesh in document.get("meshes", []):
        for primitive in mesh.get("primitives", []):
            accessor = primitive.get("indices")
            if not isinstance(accessor, int) or not 0 <= accessor < len(accessors):
                raise ValueError(f"GLB primitive has no valid index accessor: {path}")
            count = accessors[accessor].get("count")
            if not isinstance(count, int) or count % 3:
                raise ValueError(f"GLB index count is not triangulated: {path}")
            total += count // 3
    return total


def flatten_groups(groups: Any) -> list[dict[str, Any]]:
    if not isinstance(groups, list):
        raise ValueError("model groups must be an array")
    ranges: list[dict[str, Any]] = []

    def visit(group: Any, inherited_two_sided: bool = False) -> None:
        if not isinstance(group, dict):
            raise ValueError("model group entry must be an object")
        two_sided = inherited_two_sided or bool(get(group, "TwoSided", "two_sided"))
        primitive = get(group, "Primitive", "primitive")
        if primitive is not None:
            if not isinstance(primitive, dict):
                raise ValueError("group primitive must be an object")
            triangle_range = get(primitive, "TriangleRange", "glb_triangle_range")
            colour = get(primitive, "Colour", "colour")
            if not isinstance(triangle_range, list) or len(triangle_range) != 2:
                raise ValueError("primitive has no two-element glb_triangle_range")
            start, count = triangle_range
            if not all(isinstance(item, int) and not isinstance(item, bool) and item >= 0 for item in (start, count)):
                raise ValueError("primitive triangle range must contain non-negative integers")
            if not isinstance(colour, int) or isinstance(colour, bool) or not 0 <= colour <= 0xffff:
                raise ValueError("primitive source colour is not a 16-bit word")
            # Zero-count source nodes are metadata only; they do not own triangles.
            if count:
                ranges.append({"triangle_start": start, "triangle_count": count, "source_colour": colour, "two_sided": two_sided})
        children = get(group, "Children", "children") or []
        if not isinstance(children, list):
            raise ValueError("group children must be an array")
        for child in children:
            visit(child, two_sided)

    for group in groups:
        visit(group)
    return ranges


def validate_coverage(ranges: list[dict[str, Any]], triangle_count: int) -> None:
    cursor = 0
    for row in sorted(ranges, key=lambda item: item["triangle_start"]):
        start, count = row["triangle_start"], row["triangle_count"]
        if start != cursor:
            raise ValueError(f"triangle range gap/overlap at {cursor}, found {start}")
        cursor += count
    if cursor != triangle_count:
        raise ValueError(f"appearance covers {cursor}/{triangle_count} triangles")


def prepare_inputs(prepared_dir: Path) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    root = prepared_dir.expanduser().resolve()
    index_path = root / "world" / "index.json"
    bundle = read_json(index_path)
    geometries = get(bundle, "Geometries", "geometries")
    palettes = get(bundle, "Palettes", "palettes")
    if not isinstance(geometries, dict) or not isinstance(palettes, dict):
        raise ValueError(f"world index needs geometries and palettes maps: {index_path}")

    models = []
    for model_id in MODEL_IDS:
        model = f"{model_id:03d}"
        key = f"model/{model}"
        geometry = geometries.get(key)
        if not isinstance(geometry, dict):
            raise ValueError(f"prepared world is missing {key}")
        glb = get(geometry, "GLB", "glb")
        if not isinstance(glb, str) or not glb or Path(glb).is_absolute() or ".." in Path(glb).parts:
            raise ValueError(f"{key} has unsafe GLB path {glb!r}")
        triangle_count = triangles_in_glb(root / "world" / glb)
        groups = list(get(geometry, "PlaneGroups", "plane_groups") or []) + list(get(geometry, "DirectGroups", "direct_groups") or [])
        ranges = flatten_groups(groups)
        validate_coverage(ranges, triangle_count)
        models.append({"model": model, "triangle_count": triangle_count, "primitives": ranges})

    decoded_palettes = []
    for palette_id, palette in sorted(palettes.items()):
        if not isinstance(palette, dict):
            raise ValueError(f"palette {palette_id} is not an object")
        rgb6 = decode_rgb6(get(palette, "RGB6", "rgb6"), f"palette {palette_id} RGB6")
        decoded_palettes.append({"id": str(palette_id), "rgb6_base64": base64.b64encode(rgb6).decode("ascii")})
    return models, decoded_palettes


def write_outputs(models: list[dict[str, Any]], palettes: list[dict[str, Any]], output_dir: Path, force: bool = False) -> dict[str, Any]:
    output = output_dir.expanduser().resolve()
    manifest_path = output / "appearance-manifest.json"
    if manifest_path.exists() and not force:
        raise ValueError(f"{manifest_path} already exists; pass --force to replace generated output")
    (output / "models").mkdir(parents=True, exist_ok=True)
    (output / "palettes").mkdir(parents=True, exist_ok=True)

    manifest: dict[str, Any] = {"schema": 1, "models": [], "palettes": []}
    for model in models:
        model_id = model["model"]
        relative = f"models/{model_id}.json"
        (output / relative).write_text(json.dumps(model, indent=2) + "\n", encoding="utf-8")
        manifest["models"].append({"id": model_id, "file": relative})
    # The current viewer consumes a combined appearance document. Include all
    # model mappings in each private palette document; select the active model
    # at runtime. This avoids palette/model cross-product files and schema mismatch.
    for palette in palettes:
        palette_id = palette["id"]
        safe_id = "".join(ch if ch.isalnum() or ch in "-_" else "_" for ch in palette_id)
        relative = f"palettes/{safe_id}.json"
        document = {
            "palette": palette_id,
            "palette_rgb6_base64": palette["rgb6_base64"],
            "models": {item["model"]: {"triangle_count": item["triangle_count"], "primitives": item["primitives"]} for item in models},
        }
        (output / relative).write_text(json.dumps(document, indent=2) + "\n", encoding="utf-8")
        manifest["palettes"].append({"id": palette_id, "name": palette_id, "file": relative})
    manifest_path.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    return manifest


def extract(prepared_dir: Path, output_dir: Path, force: bool = False) -> dict[str, Any]:
    models, palettes = prepare_inputs(prepared_dir)
    return write_outputs(models, palettes, output_dir, force)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("prepared_dir", type=Path, help="loose prepared directory containing world/index.json and GLBs")
    parser.add_argument("--output", type=Path, default=Path(__file__).parent / "viewer" / "local", help="private output directory (default: webvr/viewer/local)")
    parser.add_argument("--force", action="store_true", help="replace already-generated runtime JSON files")
    args = parser.parse_args()
    try:
        manifest = extract(args.prepared_dir, args.output, args.force)
    except (OSError, ValueError, json.JSONDecodeError) as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 2
    print(f"Wrote {len(manifest['models'])} model mappings and {len(manifest['palettes'])} palettes to {args.output}")
    print("These derived source-asset files are private runtime data; do not commit them.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
