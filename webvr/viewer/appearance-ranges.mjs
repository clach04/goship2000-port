// Range mapping is pure so it can be regression-tested without a browser.
export function buildAppearanceGroups(primitives, triangleCount) {
  if (!Array.isArray(primitives)) throw new Error('appearance primitives must be an array');
  if (!Number.isInteger(triangleCount) || triangleCount < 0) throw new Error(`invalid GLB triangle count ${triangleCount}`);
  const groups = [];
  let cursor = 0;
  let diagnosticTriangles = 0;
  for (const primitive of [...primitives].sort((a, b) => a.triangle_start - b.triangle_start)) {
    const { triangle_start: start, triangle_count: count, source_colour: word } = primitive;
    if (!Number.isInteger(start) || !Number.isInteger(count) || start < 0 || count < 0 || start + count > triangleCount) {
      throw new Error(`invalid triangle range ${start}+${count} for ${triangleCount} GLB triangles`);
    }
    if (!Number.isInteger(word) || word < 0 || word > 0xffff) throw new Error(`invalid source color word ${word}`);
    if (!count) continue;
    if (start !== cursor) throw new Error(`triangle range gap/overlap at ${cursor}, found ${start}`);
    const hi = (word >>> 8) & 0xff;
    const lo = word & 0xff;
    const paletteIndex = lo !== 0 && lo === hi ? lo : null;
    if (paletteIndex === null) diagnosticTriangles += count;
    groups.push({ start, count, materialIndex: paletteIndex ?? 256, paletteIndex });
    cursor += count;
  }
  if (cursor !== triangleCount) throw new Error(`appearance covers ${cursor}/${triangleCount} triangles`);
  return { groups, diagnosticTriangles };
}
