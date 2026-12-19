// @ts-nocheck
/**
 * RGBA (sRGB code values, what the canvas holds) to planar 8-bit 4:2:0 YCbCr, BT.709 matrix, limited range.
 *
 * This is the conversion the default (non colour-managed) native export used to leave to ffmpeg
 * (`scale=out_color_matrix=bt709:out_range=tv`, see COLOR_PIPELINE_ARGS): the gamma-coded R'G'B' values go through the
 * BT.709 matrix directly. Chroma is subsampled the way swscale does it, so the file matches the one ffmpeg used to make
 * from RGBA: pairs of pixels are averaged horizontally, then an 8-tap bicubic filter (Keys, B = 0, C = 0.6, centred between
 * the two source rows of each chroma row, edge rows clamped) halves the height. The GPU converter in
 * video/gpu-frame-readback.ts runs the same arithmetic in WGSL; this CPU version is its reference in tests and the
 * fallback when the GPU path fails mid-export.
 */

function keysCubic(distance: number, b = 0, c = 0.6): number {
  const d = Math.abs(distance);
  if (d < 1) return ((12 - 9 * b - 6 * c) * d ** 3 + (-18 + 12 * b + 6 * c) * d ** 2 + (6 - 2 * b)) / 6;
  if (d < 2) return ((-b - 6 * c) * d ** 3 + (6 * b + 30 * c) * d ** 2 + (-12 * b - 48 * c) * d + (8 * b + 24 * c)) / 6;
  return 0;
}

/**
 * Weights of the vertical chroma filter for source rows 2i - 3 .. 2i + 4 (the chroma sample sits at row 2i + 0.5, the
 * kernel is stretched by the factor 2 of the downscale). Normalised to sum to 1.
 */
export const I420_CHROMA_TAPS: readonly number[] = (() => {
  const raw = Array.from({ length: 8 }, (_, k) => keysCubic((k - 3 - 0.5) / 2));
  const sum = raw.reduce((a, v) => a + v, 0);
  return raw.map((v) => v / sum);
})();

export const I420_LUMA = { r: 0.2126, g: 0.7152, b: 0.0722 } as const;

/**
 * Fixed-point (2^-15) BT.709 limited-range luma weights, the values that reproduce ffmpeg's RGBA to YUV output for
 * all but 0.15% of the samples (those differ by one code value): Y = (R*5984 + G*20128 + B*2032 + (16.5 << 15)) >> 15.
 */
export const I420_LUMA_FIXED = { r: 5984, g: 20128, b: 2032, offset: 33 << 14 } as const;

/** Bytes of one I420 frame: Y plane, then the Cb plane, then the Cr plane. */
export function i420ByteLength(width: number, height: number): number {
  return width * height + 2 * (width / 2) * (height / 2);
}

export interface I420Scratch {
  width: number;
  height: number;
  cbRows: Float32Array;
  crRows: Float32Array;
}

export function createI420Scratch(width: number, height: number): I420Scratch {
  if (width % 2 !== 0 || height % 2 !== 0) throw new Error(`4:2:0 needs even frame dimensions, got ${width}x${height}.`);
  const size = (width / 2) * height;
  return { width, height, cbRows: new Float32Array(size), crRows: new Float32Array(size) };
}

/** `rgba` is width * height * 4 bytes; both dimensions must be even. */
export function rgbaToI420Bt709(
  rgba: Uint8ClampedArray | Uint8Array,
  width: number,
  height: number,
  target?: ArrayBuffer,
  scratch?: I420Scratch,
): ArrayBuffer {
  if (width % 2 !== 0 || height % 2 !== 0) throw new Error(`4:2:0 needs even frame dimensions, got ${width}x${height}.`);
  const out = new Uint8Array(target && target.byteLength === i420ByteLength(width, height) ? target : new ArrayBuffer(i420ByteLength(width, height)));
  const chromaWidth = width / 2;
  const chromaHeight = height / 2;
  const planeSize = width * height;
  const chromaSize = chromaWidth * chromaHeight;
  const chromaRowSize = chromaWidth * height;
  const cbRows = scratch && scratch.width === width && scratch.height === height && scratch.cbRows.length === chromaRowSize
    ? scratch.cbRows
    : new Float32Array(chromaRowSize);
  const crRows = scratch && scratch.width === width && scratch.height === height && scratch.crRows.length === chromaRowSize
    ? scratch.crRows
    : new Float32Array(chromaRowSize);
  const fr = Math.fround;
  const lr = I420_LUMA.r;
  const lg = I420_LUMA.g;
  const lb = I420_LUMA.b;
  const cbDiv = 2 * (1 - lb);
  const crDiv = 2 * (1 - lr);
  const { r: yr, g: yg, b: yb, offset: yo } = I420_LUMA_FIXED;
  for (let y = 0; y < height; y++) {
    let o = y * width * 4;
    let p = y * width;
    let row = y * chromaWidth;
    for (let cx = 0; cx < chromaWidth; cx++, o += 8, p += 2, row++) {
      const r0 = rgba[o];
      const g0 = rgba[o + 1];
      const b0 = rgba[o + 2];
      out[p] = (yr * r0 + yg * g0 + yb * b0 + yo) >> 15;
      const rn0 = r0 / 255;
      const gn0 = g0 / 255;
      const bn0 = b0 / 255;
      const yn0 = lr * rn0 + lg * gn0 + lb * bn0;
      const cb0 = 128 + (224 * (bn0 - yn0)) / cbDiv;
      const cr0 = 128 + (224 * (rn0 - yn0)) / crDiv;
      const o1 = o + 4;
      const r1 = rgba[o1];
      const g1 = rgba[o1 + 1];
      const b1 = rgba[o1 + 2];
      out[p + 1] = (yr * r1 + yg * g1 + yb * b1 + yo) >> 15;
      const rn1 = r1 / 255;
      const gn1 = g1 / 255;
      const bn1 = b1 / 255;
      const yn1 = lr * rn1 + lg * gn1 + lb * bn1;
      cbRows[row] = (fr(cb0) + fr(128 + (224 * (bn1 - yn1)) / cbDiv)) / 2;
      crRows[row] = (fr(cr0) + fr(128 + (224 * (rn1 - yn1)) / crDiv)) / 2;
    }
  }
  // Vertical: the 8-tap filter, rows past either edge repeat the edge row.
  for (let cy = 0; cy < chromaHeight; cy++) {
    for (let cx = 0; cx < chromaWidth; cx++) {
      let u = 0;
      let v = 0;
      for (let k = 0; k < 8; k++) {
        const row = Math.min(height - 1, Math.max(0, cy * 2 - 3 + k));
        u += I420_CHROMA_TAPS[k] * cbRows[row * chromaWidth + cx];
        v += I420_CHROMA_TAPS[k] * crRows[row * chromaWidth + cx];
      }
      const o = cy * chromaWidth + cx;
      out[planeSize + o] = Math.max(16, Math.min(240, Math.floor(u + 0.5)));
      out[planeSize + chromaSize + o] = Math.max(16, Math.min(240, Math.floor(v + 0.5)));
    }
  }

  return out.buffer;
}
