import test from 'node:test';
import assert from 'node:assert/strict';
import { buildAppearanceGroups } from './appearance-ranges.mjs';

test('only source-marked palette ranges select DoubleSide palette materials', () => {
  const result = buildAppearanceGroups([
    { triangle_start: 0, triangle_count: 2, source_colour: 0x6868 },
    { triangle_start: 2, triangle_count: 1, source_colour: 0x6868, two_sided: true },
    { triangle_start: 3, triangle_count: 1, source_colour: 0x0000, two_sided: true },
  ], 4);

  assert.deepEqual(result.groups.map(({ materialIndex, twoSided }) => ({ materialIndex, twoSided })), [
    { materialIndex: 0x68, twoSided: false },
    { materialIndex: 256 + 0x68, twoSided: true },
    { materialIndex: 512, twoSided: true },
  ]);
  assert.equal(result.diagnosticTriangles, 1);
  assert.equal(result.twoSidedTriangles, 2);
});

test('appearance ranges must cover the complete GLB triangle stream exactly once', () => {
  assert.throws(() => buildAppearanceGroups([
    { triangle_start: 0, triangle_count: 1, source_colour: 0x6868 },
    { triangle_start: 2, triangle_count: 1, source_colour: 0x6868 },
  ], 3), /gap\/overlap/);
  assert.throws(() => buildAppearanceGroups([
    { triangle_start: 0, triangle_count: 1, source_colour: 0x6868 },
  ], 2), /covers 1\/2/);
});

test('two_sided is opt-in and must be a boolean when supplied', () => {
  const result = buildAppearanceGroups([
    { triangle_start: 0, triangle_count: 1, source_colour: 0x6868 },
  ], 1);
  assert.equal(result.groups[0].twoSided, false);
  assert.throws(() => buildAppearanceGroups([
    { triangle_start: 0, triangle_count: 1, source_colour: 0x6868, two_sided: 1 },
  ], 1), /invalid two_sided/);
});
