#!/usr/bin/env python3
"""Inventory GoShip aircraft IDs and their prepared GLB model paths.

Read-only: scans a loose GoShip prepared-assets directory. It does not read or
modify the original game installation or the prepared files.

Usage:
    py list_aircraft_models.py C:\\path\\to\\prepared
    py list_aircraft_models.py C:\\path\\to\\prepared --format json
    py list_aircraft_models.py C:\\path\\to\\prepared --format csv
"""

from __future__ import annotations

import argparse
import base64
import binascii
import csv
import json
import sys
from pathlib import Path
from typing import Any


def read_json(path: Path) -> dict[str, Any]:
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, UnicodeError, json.JSONDecodeError) as exc:
        raise ValueError(f"cannot read JSON {path}: {exc}") from exc
    if not isinstance(value, dict):
        raise ValueError(f"expected a JSON object in {path}")
    return value


def field(obj: dict[str, Any], go_name: str, json_name: str) -> Any:
    """Accept Go's default exported field name and an explicit JSON tag."""
    return obj.get(json_name, obj.get(go_name))


def prepared_file(root: Path, relative: str) -> Path:
    """Resolve a manifest path without allowing absolute paths or traversal."""
    candidate = Path(relative)
    if candidate.is_absolute() or ".." in candidate.parts:
        raise ValueError(f"unsafe prepared-asset path: {relative!r}")
    resolved = (root / candidate).resolve()
    try:
        resolved.relative_to(root.resolve())
    except ValueError as exc:
        raise ValueError(f"prepared-asset path escapes input directory: {relative!r}") from exc
    return resolved


def decode_record(value: Any, label: str) -> bytes:
    if not isinstance(value, str):
        raise ValueError(f"{label} is not a base64-encoded Go byte slice")
    try:
        return base64.b64decode(value, validate=True)
    except (ValueError, binascii.Error) as exc:
        raise ValueError(f"{label} contains invalid base64: {exc}") from exc


def c_string(raw: bytes) -> str:
    return raw.split(b"\0", 1)[0].decode("ascii", errors="replace").strip()


def inventory(prepared_dir: Path) -> list[dict[str, Any]]:
    root = prepared_dir.expanduser().resolve()
    if not root.is_dir():
        raise ValueError(f"prepared directory does not exist or is not a directory: {root}")

    manifest = read_json(root / "manifest.json")
    mission_metadata = field(manifest, "MissionMetadata", "mission_metadata")
    if not isinstance(mission_metadata, str) or not mission_metadata:
        raise ValueError("manifest does not name mission_preparation_metadata")
    mission = read_json(prepared_file(root, mission_metadata))

    # Go encodes map[int][]byte keys as decimal JSON strings and []byte values
    # as base64 strings.
    definitions = field(mission, "AircraftDefinitions", "aircraft_definitions")
    if not isinstance(definitions, dict):
        raise ValueError("mission metadata has no AircraftDefinitions map")

    world_path = root / "world" / "index.json"
    world = read_json(world_path)
    geometries = field(world, "Geometries", "geometries")
    if not isinstance(geometries, dict):
        raise ValueError(f"world metadata has no Geometries map: {world_path}")

    rows: list[dict[str, Any]] = []
    for aircraft_id in range(8):
        encoded = definitions.get(str(aircraft_id))
        if encoded is None:
            raise ValueError(f"aircraft definition {aircraft_id} is missing")
        record = decode_record(encoded, f"AircraftDefinitions[{aircraft_id}]")
        if len(record) != 252:
            raise ValueError(
                f"aircraft definition {aircraft_id} has {len(record)} bytes; expected 252"
            )
        if record[0] != aircraft_id:
            raise ValueError(
                f"aircraft definition key {aircraft_id} disagrees with SHHD ID {record[0]}"
            )

        # GoShip reads SHHD byte 2 as the model ID when constructing the flight.
        model_id = record[2]
        geometry_id = f"model/{model_id:03d}"
        geometry = geometries.get(geometry_id)
        if not isinstance(geometry, dict):
            raise ValueError(
                f"aircraft {aircraft_id} refers to {geometry_id}, absent from {world_path}"
            )

        glb = field(geometry, "GLB", "glb")
        if not isinstance(glb, str) or not glb:
            raise ValueError(f"{geometry_id} does not declare a GLB path")
        mesh_relative = (Path("world") / glb).as_posix()
        mesh_path = prepared_file(root, mesh_relative)
        model_name = field(geometry, "Name", "name") or ""
        aircraft_name = c_string(record[0x26:]) or str(model_name or geometry_id)

        rows.append(
            {
                "aircraft_id": aircraft_id,
                "aircraft_name": aircraft_name,
                "model_id": model_id,
                "geometry_id": geometry_id,
                "model_name": model_name,
                "mesh": mesh_relative,
                "mesh_exists": mesh_path.is_file(),
            }
        )
    return rows


def main() -> int:
    parser = argparse.ArgumentParser(
        description="List aircraft-to-model mappings in a loose GoShip prepared-assets directory."
    )
    parser.add_argument(
        "prepared_dir",
        type=Path,
        help="loose preparation output containing manifest.json and world/index.json",
    )
    parser.add_argument("--format", choices=("table", "csv", "json"), default="table")
    args = parser.parse_args()

    try:
        rows = inventory(args.prepared_dir)
    except ValueError as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 2

    if args.format == "json":
        print(json.dumps(rows, indent=2))
    elif args.format == "csv":
        writer = csv.DictWriter(sys.stdout, fieldnames=list(rows[0]))
        writer.writeheader()
        writer.writerows(rows)
    else:
        headers = ("ID", "Aircraft", "Model ID", "Model name", "Prepared GLB", "File")
        table = [
            (
                str(row["aircraft_id"]),
                row["aircraft_name"],
                str(row["model_id"]),
                str(row["model_name"]),
                row["mesh"],
                "OK" if row["mesh_exists"] else "MISSING",
            )
            for row in rows
        ]
        widths = [max(len(headers[i]), *(len(row[i]) for row in table)) for i in range(len(headers))]
        print("  ".join(headers[i].ljust(widths[i]) for i in range(len(headers))))
        print("  ".join("-" * width for width in widths))
        for row in table:
            print("  ".join(row[i].ljust(widths[i]) for i in range(len(headers))))

    missing = [row["mesh"] for row in rows if not row["mesh_exists"]]
    if missing:
        print(f"warning: {len(missing)} referenced GLB file(s) are missing", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
