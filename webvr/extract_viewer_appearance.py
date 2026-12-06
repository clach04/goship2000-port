#!/usr/bin/env python3
"""Extract private WebXR model ranges and RGB6 palettes from prepared assets.

This tool reads a locally prepared GoShip asset directory and writes browser
runtime JSON under webvr/viewer/local by default. Output contains derived source
asset information: keep it local and never commit it.
"""
from __future__ import annotations

import argparse
import base64
import json
import struct
import sys
from pathlib import Path
from typing import Any


def read_json(path: Path) -> dict[str, Any]:
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, UnicodeError, json.JSONDecodeError) as exc:
        raise ValueError(f"cannot read {path}: {exc}") from exc
    if not isinstance(value, dict):
        raise ValueError(f"expected JSON object in {path}")
    return value


def get(obj: dict[str, Any], key: str) -> Any:
    # Go JSON fields with no explicit tags preserve exported Go field names;
    # tagged fields in the world metadata use snake_case.
    return obj.get(key, obj.get("".join([key[0].lower(), key[1:]])))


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
    meshes = document.get("meshes", [])
    total = 0
    for mesh in meshes:
        for primitive in mesh.get("primitives", []):
            index = primitive.get("indices")
            if not isinstance(index, int) or index < 0 or index >= len(accessors):
                raise ValueError(f"GLB primitive has no valid index accessor: {path}")
            count = accessors[index].get("count")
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
        two_sided = inherited_two_sided or bool(get(group, "TwoSided"))
        primitive = get(group, "Primitive")
        if primitive is not None:
            if not isinstance(primitive, dict):
                raise ValueError("group primitive must be an object")
            triangle_range = get(primitive, "TriangleRange")
            colour = get(primitive, "Colour")
            if not isinstance(triangle_range, list) or len(triangle_range) != 2:
                raise ValueError("primitive has no two-element GLB triangle range")
            start, count = triangle_range
            if not all(isinstance(value, int) and value >= 0 for value in (start, count)):
                raise ValueError("primitive triangle range must contain non-negative integers")
            if not isinstance(colour, int) or not 0 <= colour <= 0xffff:
                raise ValueError("primitive source colour is not a 16-bit word")
            if count:
                ranges.append({"triangle_start": start, "triangle_count": count, "source_colour": colour, "two_sided": two_sided})
        children = get(group, "Children") or []
        if not isinstance(children, list):
            raise ValueError("group children must be an array")
        for child in children:
            visit(child, two_sided)

    for group in groups:
        visit(group)
    return ranges


def validate_coverage(ranges: list[dict[str, Any]], triangle_count: int) -> None:
    ordered = sorted(ranges, key=lambda row: row["triangle_start"])
    cursor = 0
    for row in ordered:
        start, count = row["triangle_start"], row["triangle_count"]
        if start != cursor:
            raise ValueError(f"triangle range gap/overlap at {cursor}, found {start}")
        cursor += count
    if cursor != triangle_count:
        raise ValueError(f"appearance covers {cursor}/{triangle_count} triangles")


def extract(prepared_dir: Path, output_dir: Path, force: bool = False) -> dict[str, Any]:
    root = prepared_dir.expanduser().resolve()
    index_path = root / "world" / "index.json"
    bundle = read_json(index_path)
    geometries = get(bundle, "Geometries")
    palettes = get(bundle, "Palettes")
    if not isinstance(geometries, dict) or not isinstance(palettes, dict):
        raise ValueError(f"world index needs geometries and palettes maps: {index_path}")

    output = output_dir.expanduser().resolve()
    manifest_path = output / "appearance-manifest.json"
    if manifest_path.exists() and not force:
        raise ValueError(f"{manifest_path} already exists; pass --force to replace generated output")
    models_dir = output / "models"
    palettes_dir = output / "palettes"
    models_dir.mkdir(parents=True, exist_ok=True)
    palettes_dir.mkdir(parents=True, exist_ok=True)

    manifest: dict[str, Any] = {"schema": 1, "models": [], "palettes": []}
    for model_id in (9, 58, 59, 122, 123, 138, 139):
        key = f"model/{model_id:03d}"
        geometry = geometries.get(key)
        if not isinstance(geometry, dict):
            raise ValueError(f"prepared world is missing {key}")
        glb = get(geometry, "GLB")
        if not isinstance(glb, str) or not glb or Path(glb).is_absolute() or ".." in Path(glb).parts:
            raise ValueError(f"{key} has unsafe GLB path {glb!r}")
        glb_path = root / "world" / glb
        triangle_count = triangles_in_glb(glb_path)
        groups = list(get(geometry, "PlaneGroups") or []) + list(get(geometry, "DirectGroups") or [])
        ranges = flatten_groups(groups)
        validate_coverage(ranges, triangle_count)
        relative = f"models/{model_id:03d}.json"
        doc = {"model": f"{model_id:03d}", "triangle_count": triangle_count, "primitives": ranges}
        (output / relative).write_text(json.dumps(doc, indent=2) + "\n", encoding="utf-8")
        manifest["models"].append({"id": f"{model_id:03d}", "file": relative})

    for palette_id, palette in sorted(palettes.items()):
        if not isinstance(palette, dict):
            raise ValueError(f"palette {palette_id} is not an object")
        rgb6 = get(palette, "RGB6")
        if not isinstance(rgb6, list) or len(rgb6) != 768 or any(not isinstance(value, int) or value < 0 or value > 63 for value in rgb6):
            raise ValueError(f"palette {palette_id} must have exactly 768 RGB6 values in range 0..63")
        safe_id = "".join(ch if ch.isalnum() or ch in "-_" else "_" for ch in str(palette_id))
        relative = f"palettes/{safe_id}.json"
        doc = {"id": str(palette_id), "rgb6_base64": base64.b64encode(bytes(rgb6)).decode("ascii")}
        (output / relative).write_text(json.dumps(doc, indent=2) + "\n", encoding="utf-8")
        manifest["palettes"].append({"id": str(palette_id), "name": str(palette_id), "file": relative})

    manifest_path.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    return manifest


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
