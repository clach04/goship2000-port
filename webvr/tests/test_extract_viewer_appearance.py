import importlib.util
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parents[1] / "extract_viewer_appearance.py"
SPEC = importlib.util.spec_from_file_location("extract_viewer_appearance", SCRIPT)
MODULE = importlib.util.module_from_spec(SPEC)
assert SPEC and SPEC.loader
SPEC.loader.exec_module(MODULE)


class AppearanceExtractionTests(unittest.TestCase):
    def test_flatten_propagates_two_sided_metadata(self):
        ranges = MODULE.flatten_groups([
            {"TwoSided": True, "Primitive": {"Colour": 0x6868, "TriangleRange": [0, 2]}},
            {"Children": [{"Primitive": {"Colour": 0x6767, "TriangleRange": [2, 1]}}]},
        ])
        self.assertEqual(ranges, [
            {"triangle_start": 0, "triangle_count": 2, "source_colour": 0x6868, "two_sided": True},
            {"triangle_start": 2, "triangle_count": 1, "source_colour": 0x6767, "two_sided": False},
        ])

    def test_coverage_requires_complete_nonoverlapping_ranges(self):
        MODULE.validate_coverage([
            {"triangle_start": 1, "triangle_count": 2},
            {"triangle_start": 0, "triangle_count": 1},
        ], 3)
        with self.assertRaisesRegex(ValueError, "gap/overlap"):
            MODULE.validate_coverage([{"triangle_start": 1, "triangle_count": 1}], 2)

    def test_palette_validation(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / "world").mkdir()
            (root / "world" / "index.json").write_text('{"geometries": {}, "palettes": {"BAD": {"rgb6": [64]}}}')
            with self.assertRaisesRegex(ValueError, "missing model"):
                MODULE.extract(root, root / "out")


if __name__ == "__main__":
    unittest.main()
