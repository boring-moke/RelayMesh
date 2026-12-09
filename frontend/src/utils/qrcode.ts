/**
 * Zero-dependency ISO/IEC 18004 QR Code encoder (Byte mode, Versions 1–12, ECC L & M)
 * with merged SVG path renderer for crisp, sub-pixel-free scannable QR codes.
 */

export type QrEccLevel = 'L' | 'M';

export interface QrMatrix {
  version: number;
  ecc: QrEccLevel;
  size: number;
  /** Row-major 0/1 module buffer of length size * size. */
  modules: Uint8Array;
}

export interface QrSvgData {
  version: number;
  ecc: QrEccLevel;
  size: number;
  quietZone: number;
  viewBoxSize: number;
  pathD: string;
}

interface EccSpec {
  ecPerBlock: number;
  /** [blockCount, dataCodewordsPerBlock] pairs (group 1 and optional group 2). */
  groups: ReadonlyArray<readonly [number, number]>;
}

// ISO/IEC 18004 Table 9 — Versions 1..12 for Error Correction Levels L and M.
const VERSION_SPECS: ReadonlyArray<Record<QrEccLevel, EccSpec>> = [
  // v1 (21x21, 26 total codewords)
  { L: { ecPerBlock: 7, groups: [[1, 19]] }, M: { ecPerBlock: 10, groups: [[1, 16]] } },
  // v2 (25x25, 44 total)
  { L: { ecPerBlock: 10, groups: [[1, 34]] }, M: { ecPerBlock: 16, groups: [[1, 28]] } },
  // v3 (29x29, 70 total)
  { L: { ecPerBlock: 15, groups: [[1, 55]] }, M: { ecPerBlock: 26, groups: [[1, 44]] } },
  // v4 (33x33, 100 total)
  { L: { ecPerBlock: 20, groups: [[1, 80]] }, M: { ecPerBlock: 18, groups: [[2, 32]] } },
  // v5 (37x37, 134 total)
  { L: { ecPerBlock: 26, groups: [[1, 108]] }, M: { ecPerBlock: 24, groups: [[2, 43]] } },
  // v6 (41x41, 172 total)
  { L: { ecPerBlock: 18, groups: [[2, 68]] }, M: { ecPerBlock: 16, groups: [[4, 27]] } },
  // v7 (45x45, 196 total)
  { L: { ecPerBlock: 20, groups: [[2, 78]] }, M: { ecPerBlock: 18, groups: [[4, 31]] } },
  // v8 (49x49, 242 total)
  { L: { ecPerBlock: 24, groups: [[2, 97]] }, M: { ecPerBlock: 22, groups: [[2, 38], [2, 39]] } },
  // v9 (53x53, 292 total)
  { L: { ecPerBlock: 30, groups: [[2, 116]] }, M: { ecPerBlock: 22, groups: [[3, 36], [2, 37]] } },
  // v10 (57x57, 346 total)
  { L: { ecPerBlock: 18, groups: [[2, 68], [2, 69]] }, M: { ecPerBlock: 26, groups: [[4, 43], [1, 44]] } },
  // v11 (61x61, 404 total)
  { L: { ecPerBlock: 20, groups: [[4, 81]] }, M: { ecPerBlock: 30, groups: [[1, 50], [4, 51]] } },
  // v12 (65x65, 466 total)
  { L: { ecPerBlock: 24, groups: [[2, 92], [2, 93]] }, M: { ecPerBlock: 22, groups: [[6, 36], [2, 37]] } },
];

// ISO/IEC 18004 Annex E — Alignment pattern center coordinates for Versions 1..12.
const ALIGNMENT_COORDS: ReadonlyArray<ReadonlyArray<number>> = [
  [],
  [6, 18],
  [6, 22],
  [6, 26],
  [6, 30],
  [6, 34],
  [6, 22, 38],
  [6, 24, 42],
  [6, 26, 46],
  [6, 28, 50],
  [6, 30, 54],
  [6, 32, 58],
];

// Precompute GF(256) log / antilog tables with primitive polynomial 0x11d.
const GF_EXP = new Uint8Array(512);
const GF_LOG = new Uint8Array(256);
(() => {
  let x = 1;
  for (let i = 0; i < 255; i++) {
    GF_EXP[i] = x;
    GF_LOG[x] = i;
    x <<= 1;
    if (x & 0x100) x ^= 0x11d;
  }
  for (let i = 255; i < 512; i++) {
    GF_EXP[i] = GF_EXP[i - 255];
  }
})();

function gfMul(a: number, b: number): number {
  return a === 0 || b === 0 ? 0 : GF_EXP[GF_LOG[a] + GF_LOG[b]];
}

function rsGeneratorPoly(degree: number): Uint8Array {
  let poly = new Uint8Array([1]);
  for (let i = 0; i < degree; i++) {
    const next = new Uint8Array(poly.length + 1);
    const factor = GF_EXP[i];
    for (let j = 0; j < poly.length; j++) {
      next[j] ^= poly[j];
      next[j + 1] ^= gfMul(poly[j], factor);
    }
    poly = next;
  }
  return poly;
}

function rsComputeEcc(data: Uint8Array, ecCount: number): Uint8Array {
  const gen = rsGeneratorPoly(ecCount);
  const rem = new Uint8Array(ecCount);
  for (let i = 0; i < data.length; i++) {
    const lead = data[i] ^ rem[0];
    for (let j = 0; j < ecCount - 1; j++) {
      rem[j] = rem[j + 1] ^ gfMul(gen[j + 1], lead);
    }
    rem[ecCount - 1] = gfMul(gen[ecCount], lead);
  }
  return rem;
}

function totalDataCodewords(spec: EccSpec): number {
  let sum = 0;
  for (const [count, dc] of spec.groups) sum += count * dc;
  return sum;
}

function selectVersionAndEcc(byteLen: number, preferredEcc: QrEccLevel): { version: number; ecc: QrEccLevel } {
  const tryOrder: QrEccLevel[] = preferredEcc === 'M' ? ['M', 'L'] : ['L'];
  for (const ecc of tryOrder) {
    for (let v = 1; v <= VERSION_SPECS.length; v++) {
      const dataCapBytes = totalDataCodewords(VERSION_SPECS[v - 1][ecc]);
      const countBits = v <= 9 ? 8 : 16;
      const neededBits = 4 + countBits + byteLen * 8;
      if (neededBits <= dataCapBytes * 8) {
        return { version: v, ecc };
      }
    }
  }
  throw new Error(`QR payload (${byteLen} bytes) exceeds Version 12 capacity`);
}

function encodeDataCodewords(bytes: Uint8Array, version: number, dataCapBytes: number): Uint8Array {
  const capBits = dataCapBytes * 8;
  const bits: number[] = [];
  const pushBits = (val: number, len: number) => {
    for (let i = len - 1; i >= 0; i--) bits.push((val >>> i) & 1);
  };

  // Byte mode indicator: 0100
  pushBits(0b0100, 4);
  // Character count indicator: 8 bits for v1..9, 16 bits for v10..26
  pushBits(bytes.length, version <= 9 ? 8 : 16);
  for (let i = 0; i < bytes.length; i++) {
    pushBits(bytes[i], 8);
  }

  // Terminator (up to 4 zero bits)
  const termLen = Math.min(4, capBits - bits.length);
  for (let i = 0; i < termLen; i++) bits.push(0);
  // Pad to byte boundary
  while (bits.length % 8 !== 0) bits.push(0);

  const out = new Uint8Array(dataCapBytes);
  let byteIdx = 0;
  for (let i = 0; i < bits.length; i += 8) {
    let b = 0;
    for (let j = 0; j < 8; j++) b = (b << 1) | bits[i + j];
    out[byteIdx++] = b;
  }

  // Pad codewords 0xEC, 0x11 alternating
  let toggle = 0;
  while (byteIdx < dataCapBytes) {
    out[byteIdx++] = toggle === 0 ? 0xec : 0x11;
    toggle ^= 1;
  }
  return out;
}

function interleaveBlocks(data: Uint8Array, spec: EccSpec): Uint8Array {
  const dataBlocks: Uint8Array[] = [];
  const eccBlocks: Uint8Array[] = [];
  let offset = 0;
  let maxDataLen = 0;

  for (const [count, dc] of spec.groups) {
    for (let i = 0; i < count; i++) {
      const slice = data.subarray(offset, offset + dc);
      offset += dc;
      dataBlocks.push(slice);
      eccBlocks.push(rsComputeEcc(slice, spec.ecPerBlock));
      if (dc > maxDataLen) maxDataLen = dc;
    }
  }

  const totalLen = data.length + dataBlocks.length * spec.ecPerBlock;
  const result = new Uint8Array(totalLen);
  let pos = 0;

  for (let i = 0; i < maxDataLen; i++) {
    for (const blk of dataBlocks) {
      if (i < blk.length) result[pos++] = blk[i];
    }
  }
  for (let i = 0; i < spec.ecPerBlock; i++) {
    for (const ecc of eccBlocks) {
      result[pos++] = ecc[i];
    }
  }
  return result;
}

function bchFormatBits(ecc: QrEccLevel, mask: number): number {
  const ecIndicator = ecc === 'L' ? 0b01 : 0b00;
  const data = (ecIndicator << 3) | (mask & 0b111);
  let rem = data << 10;
  for (let i = 14; i >= 10; i--) {
    if ((rem >>> i) & 1) rem ^= 0x537 << (i - 10);
  }
  return ((data << 10) | rem) ^ 0x5412;
}

function bchVersionBits(version: number): number {
  let rem = version << 12;
  for (let i = 17; i >= 12; i--) {
    if ((rem >>> i) & 1) rem ^= 0x1f25 << (i - 12);
  }
  return (version << 12) | rem;
}

function buildFunctionTemplate(version: number): { size: number; base: Uint8Array; isFunc: Uint8Array } {
  const size = 17 + version * 4;
  const base = new Uint8Array(size * size);
  const isFunc = new Uint8Array(size * size);

  const setFn = (r: number, c: number, dark: number) => {
    if (r < 0 || c < 0 || r >= size || c >= size) return;
    const idx = r * size + c;
    base[idx] = dark ? 1 : 0;
    isFunc[idx] = 1;
  };

  // Finder patterns + 1-module separators
  const drawFinder = (top: number, left: number) => {
    for (let dr = -1; dr <= 7; dr++) {
      for (let dc = -1; dc <= 7; dc++) {
        const r = top + dr;
        const c = left + dc;
        if (r < 0 || c < 0 || r >= size || c >= size) continue;
        const inOuter = dr >= 0 && dr <= 6 && dc >= 0 && dc <= 6;
        const dist = Math.max(Math.abs(dr - 3), Math.abs(dc - 3));
        const dark = inOuter && dist !== 2 ? 1 : 0;
        setFn(r, c, dark);
      }
    }
  };
  drawFinder(0, 0);
  drawFinder(0, size - 7);
  drawFinder(size - 7, 0);

  // Timing patterns
  for (let i = 8; i < size - 8; i++) {
    const bit = i % 2 === 0 ? 1 : 0;
    setFn(6, i, bit);
    setFn(i, 6, bit);
  }

  // Alignment patterns
  const coords = ALIGNMENT_COORDS[version - 1];
  for (const rCenter of coords) {
    for (const cCenter of coords) {
      const overlapsFinder =
        (rCenter <= 8 && cCenter <= 8) ||
        (rCenter <= 8 && cCenter >= size - 9) ||
        (rCenter >= size - 9 && cCenter <= 8);
      if (overlapsFinder) continue;
      for (let dr = -2; dr <= 2; dr++) {
        for (let dc = -2; dc <= 2; dc++) {
          const dark = Math.max(Math.abs(dr), Math.abs(dc)) !== 1 ? 1 : 0;
          setFn(rCenter + dr, cCenter + dc, dark);
        }
      }
    }
  }

  // Reserve format info areas + fixed dark module
  for (let i = 0; i <= 8; i++) {
    if (i !== 6) {
      setFn(8, i, 0);
      setFn(i, 8, 0);
    }
  }
  for (let i = 0; i < 8; i++) {
    setFn(8, size - 1 - i, 0);
    setFn(size - 1 - i, 8, 0);
  }
  setFn(size - 8, 8, 1);

  // Version information (Versions 7+)
  if (version >= 7) {
    const vBits = bchVersionBits(version);
    for (let i = 0; i < 18; i++) {
      const bit = (vBits >>> i) & 1;
      const r = Math.floor(i / 3);
      const c = size - 11 + (i % 3);
      setFn(r, c, bit);
      setFn(c, r, bit);
    }
  }

  return { size, base, isFunc };
}

function writeFormatInfo(modules: Uint8Array, size: number, ecc: QrEccLevel, mask: number): void {
  const bits = bchFormatBits(ecc, mask);
  // First copy around top-left finder (MSB bit 14 -> LSB bit 0)
  const copy1Coords: ReadonlyArray<readonly [number, number]> = [
    [8, 0], [8, 1], [8, 2], [8, 3], [8, 4], [8, 5], [8, 7], [8, 8],
    [7, 8], [5, 8], [4, 8], [3, 8], [2, 8], [1, 8], [0, 8],
  ];
  for (let i = 0; i < 15; i++) {
    const bit = (bits >>> (14 - i)) & 1;
    const [r, c] = copy1Coords[i];
    modules[r * size + c] = bit;
  }
  // Second copy: bits 14..8 bottom-left col 8; bits 7..0 top-right row 8
  for (let i = 0; i < 7; i++) {
    const bit = (bits >>> (14 - i)) & 1;
    modules[(size - 1 - i) * size + 8] = bit;
  }
  for (let i = 0; i < 8; i++) {
    const bit = (bits >>> (7 - i)) & 1;
    modules[8 * size + (size - 8 + i)] = bit;
  }
}

function maskCondition(mask: number, r: number, c: number): boolean {
  switch (mask) {
    case 0: return ((r + c) & 1) === 0;
    case 1: return (r & 1) === 0;
    case 2: return c % 3 === 0;
    case 3: return (r + c) % 3 === 0;
    case 4: return ((Math.floor(r / 2) + Math.floor(c / 3)) & 1) === 0;
    case 5: return ((r * c) & 1) + ((r * c) % 3) === 0;
    case 6: return ((((r * c) & 1) + ((r * c) % 3)) & 1) === 0;
    case 7: return ((((r + c) & 1) + ((r * c) % 3)) & 1) === 0;
    default: return false;
  }
}

function evaluatePenalty(m: Uint8Array, size: number): number {
  let penalty = 0;

  // N1: 5+ consecutive same-color modules in rows and columns
  for (let r = 0; r < size; r++) {
    let runColor = m[r * size];
    let runLen = 1;
    for (let c = 1; c < size; c++) {
      const v = m[r * size + c];
      if (v === runColor) {
        runLen++;
      } else {
        if (runLen >= 5) penalty += runLen - 2;
        runColor = v;
        runLen = 1;
      }
    }
    if (runLen >= 5) penalty += runLen - 2;
  }
  for (let c = 0; c < size; c++) {
    let runColor = m[c];
    let runLen = 1;
    for (let r = 1; r < size; r++) {
      const v = m[r * size + c];
      if (v === runColor) {
        runLen++;
      } else {
        if (runLen >= 5) penalty += runLen - 2;
        runColor = v;
        runLen = 1;
      }
    }
    if (runLen >= 5) penalty += runLen - 2;
  }

  // N2: 2x2 blocks of identical color
  for (let r = 0; r < size - 1; r++) {
    for (let c = 0; c < size - 1; c++) {
      const v = m[r * size + c];
      if (v === m[r * size + c + 1] && v === m[(r + 1) * size + c] && v === m[(r + 1) * size + c + 1]) {
        penalty += 3;
      }
    }
  }

  // N3: 1:1:3:1:1 finder-like patterns flanked by 4 light modules
  const matchFinderPattern = (get: (i: number) => number, start: number): boolean => {
    const a =
      get(start) === 1 && get(start + 1) === 0 && get(start + 2) === 1 &&
      get(start + 3) === 1 && get(start + 4) === 1 && get(start + 5) === 0 &&
      get(start + 6) === 1 && get(start + 7) === 0 && get(start + 8) === 0 &&
      get(start + 9) === 0 && get(start + 10) === 0;
    const b =
      get(start) === 0 && get(start + 1) === 0 && get(start + 2) === 0 &&
      get(start + 3) === 0 && get(start + 4) === 1 && get(start + 5) === 0 &&
      get(start + 6) === 1 && get(start + 7) === 1 && get(start + 8) === 1 &&
      get(start + 9) === 0 && get(start + 10) === 1;
    return a || b;
  };
  for (let r = 0; r < size; r++) {
    const rowOff = r * size;
    for (let c = 0; c <= size - 11; c++) {
      if (matchFinderPattern((i) => m[rowOff + i], c)) penalty += 40;
    }
  }
  for (let c = 0; c < size; c++) {
    for (let r = 0; r <= size - 11; r++) {
      if (matchFinderPattern((i) => m[i * size + c], r)) penalty += 40;
    }
  }

  // N4: dark module balance deviation from 50%
  let dark = 0;
  for (let i = 0; i < m.length; i++) dark += m[i];
  const pct = (dark * 100) / m.length;
  const k = Math.floor(Math.abs(pct - 50) / 5);
  penalty += k * 10;

  return penalty;
}

/**
 * Encodes a UTF-8 string into an ISO/IEC 18004 QR Code matrix.
 */
export function encodeQrMatrix(text: string, preferredEcc: QrEccLevel = 'M'): QrMatrix {
  const bytes = new TextEncoder().encode(text);
  const { version, ecc } = selectVersionAndEcc(bytes.length, preferredEcc);
  const spec = VERSION_SPECS[version - 1][ecc];
  const dataCapBytes = totalDataCodewords(spec);
  const dataCodewords = encodeDataCodewords(bytes, version, dataCapBytes);
  const finalCodewords = interleaveBlocks(dataCodewords, spec);

  const { size, base, isFunc } = buildFunctionTemplate(version);

  // Place codeword bits in standard zig-zag order
  let bitIdx = 0;
  const totalBits = finalCodewords.length * 8;
  let up = true;
  for (let right = size - 1; right >= 1; right -= 2) {
    if (right === 6) right--;
    for (let step = 0; step < size; step++) {
      const r = up ? size - 1 - step : step;
      for (let dx = 0; dx < 2; dx++) {
        const c = right - dx;
        const idx = r * size + c;
        if (isFunc[idx]) continue;
        let bit = 0;
        if (bitIdx < totalBits) {
          bit = (finalCodewords[bitIdx >>> 3] >>> (7 - (bitIdx & 7))) & 1;
          bitIdx++;
        }
        base[idx] = bit;
      }
    }
    up = !up;
  }

  // Evaluate all 8 mask patterns and select the optimal one
  let bestModules = base;
  let bestPenalty = Number.POSITIVE_INFINITY;

  for (let mask = 0; mask < 8; mask++) {
    const candidate = new Uint8Array(base);
    for (let r = 0; r < size; r++) {
      for (let c = 0; c < size; c++) {
        const idx = r * size + c;
        if (!isFunc[idx] && maskCondition(mask, r, c)) {
          candidate[idx] ^= 1;
        }
      }
    }
    writeFormatInfo(candidate, size, ecc, mask);
    const score = evaluatePenalty(candidate, size);
    if (score < bestPenalty) {
      bestPenalty = score;
      bestModules = candidate;
    }
  }

  return { version, ecc, size, modules: bestModules };
}

/**
 * Builds merged SVG path data for rendering a crisp QR code in React JSX.
 */
export function buildQrSvgData(
  text: string,
  options?: { ecc?: QrEccLevel; quietZone?: number },
): QrSvgData {
  const quietZone = options?.quietZone ?? 4;
  const qr = encodeQrMatrix(text, options?.ecc ?? 'M');
  const parts: string[] = [];

  for (let r = 0; r < qr.size; r++) {
    const rowOff = r * qr.size;
    let c = 0;
    while (c < qr.size) {
      if (qr.modules[rowOff + c] === 1) {
        const start = c;
        while (c < qr.size && qr.modules[rowOff + c] === 1) c++;
        const runLen = c - start;
        parts.push(`M${start + quietZone} ${r + quietZone}h${runLen}v1h-${runLen}z`);
      } else {
        c++;
      }
    }
  }

  return {
    version: qr.version,
    ecc: qr.ecc,
    size: qr.size,
    quietZone,
    viewBoxSize: qr.size + quietZone * 2,
    pathD: parts.join(''),
  };
}

/**
 * Generates a standalone SVG string for the QR code.
 */
export function renderQrSvg(
  text: string,
  options?: { ecc?: QrEccLevel; quietZone?: number; fg?: string; bg?: string },
): string {
  const data = buildQrSvgData(text, options);
  const fg = options?.fg ?? '#0f172a';
  const bg = options?.bg ?? '#ffffff';
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${data.viewBoxSize} ${data.viewBoxSize}" shape-rendering="crispEdges"><rect width="${data.viewBoxSize}" height="${data.viewBoxSize}" fill="${bg}"/><path d="${data.pathD}" fill="${fg}"/></svg>`;
}
