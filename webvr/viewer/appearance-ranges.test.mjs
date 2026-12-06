import test from 'node:test';
import assert from 'node:assert/strict';
import { buildAppearanceGroups } from './appearance-ranges.mjs';

test('range map uses palette material index for equal nonzero bytes', () => {
  const result = buildAppearanceGroups([
    { triangle_start: 0, triangle_count: 2, source_colour: 0x6868 },
    { triangle_start: 2, triangle_count: 1, source_colour: 0 },
  ], 3);
  assert.deepEqual(result.groups.map(({ materialIndex, paletteIndex }) => ({ materialIndex, paletteIndex })), [
    { materialIndex: 0x68, paletteIndex: 0x68 },
    { materialIndex: 256, paletteIndex: null },
  ]);
  assert.equal(result.diagnosticTriangles, 1);
});

test('range map rejects gaps and incomplete coverage', () => {
  assert.throws(() => buildAppearanceGroups([
    { triangle_start: 0, triangle_count: 1, source_colour: 0x6868 },
    { triangle_start: 2, triangle_count: 1, source_colour: 0x6868 },
  ], 3), /gap\/overlap/);
  assert.throws(() => buildAppearanceGroups([
    { triangle_start: 0, triangle_count: 1, source_colour: 0x6868 },
  ], 2), /covers 1\/2/);
});
