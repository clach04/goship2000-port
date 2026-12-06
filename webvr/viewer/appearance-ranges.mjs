const DIAGNOSTIC_MATERIAL_INDEX = 512;
const PALETTE_SIZE = 256;

// Convert source primitive ranges to Three.js geometry groups. Palette ranges
// stay front-sided unless the source explicitly marks that primitive two-sided.
export function buildAppearanceGroups(primitives, triangleCount) {
  if (!Array.isArray(primitives)) throw new Error('appearance primitives must be an array');
  if (!Number.isInteger(triangleCount) || triangleCount < 0) {
    throw new Error(`invalid GLB triangle count ${triangleCount}`);
  }

  const rows = [...primitives].sort((a, b) => a.triangle_start - b.triangle_start);
  const groups = [];
  let nextTriangle = 0;
  let diagnosticTriangles = 0;
  let twoSidedTriangles = 0;

  for (const primitive of rows) {
    const { triangle_start: start, triangle_count: count, source_colour: word } = primitive;
    if (!Number.isInteger(start) || !Number.isInteger(count) || start < 0 || count < 0 || start + count > triangleCount) {
      throw new Error(`invalid triangle range ${start}+${count} for ${triangleCount} GLB triangles`);
    }
    if (!Number.isInteger(word) || word < 0 || word > 0xffff) {
      throw new Error(`invalid source color word ${word}`);
    }
    const twoSided = primitive.two_sided ?? false;
    if (typeof twoSided !== 'boolean') throw new Error(`invalid two_sided value ${twoSided}`);
    if (count === 0) continue;
    if (start !== nextTriangle) throw new Error(`triangle range gap/overlap at ${nextTriangle}, found ${start}`);

    const hi = (word >>> 8) & 0xff;
    const lo = word & 0xff;
    // Zero and unequal-byte source fills need draw-time state, so retain the
    // diagnostic material. It is already DoubleSide independently of palette.
    const paletteIndex = lo !== 0 && lo === hi ? lo : null;
    const materialIndex = paletteIndex === null
      ? DIAGNOSTIC_MATERIAL_INDEX
      : paletteIndex + (twoSided ? PALETTE_SIZE : 0);
    if (paletteIndex === null) diagnosticTriangles += count;
    if (twoSided) twoSidedTriangles += count;
    groups.push({ start, count, materialIndex, twoSided, paletteIndex });
    nextTriangle += count;
  }

  if (nextTriangle !== triangleCount) throw new Error(`appearance covers ${nextTriangle}/${triangleCount} triangles`);
  return { groups, diagnosticTriangles, twoSidedTriangles };
}
