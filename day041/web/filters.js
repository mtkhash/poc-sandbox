// 画像の加工（ステップ2）の JS 版。Rust の lib.rs・Go の main.go と同じ計算
export function grayscale(px) {
  for (let i = 0; i + 3 < px.length; i += 4) {
    const y = (77 * px[i] + 150 * px[i + 1] + 29 * px[i + 2] + 128) >> 8;
    px[i] = y;
    px[i + 1] = y;
    px[i + 2] = y;
  }
  return px;
}

function blurLine(src, dst, start, step, len, r) {
  const n = 2 * r + 1;
  const half = n >> 1;
  const at = (i) => start + Math.min(Math.max(i, 0), len - 1) * step;
  for (let c = 0; c < 4; c++) {
    let sum = 0;
    for (let k = -r; k <= r; k++) sum += src[at(k) + c];
    for (let i = 0; i < len; i++) {
      dst[start + i * step + c] = ((sum + half) / n) | 0;
      sum += src[at(i + r + 1) + c];
      sum -= src[at(i - r) + c];
    }
  }
}

export function blur(px, w, h, r) {
  const tmp = new Uint8Array(px.length);
  for (let y = 0; y < h; y++) blurLine(px, tmp, y * w * 4, 4, w, r);
  for (let x = 0; x < w; x++) blurLine(tmp, px, x * 4, w * 4, h, r);
  return px;
}

/// 決まった乱数（xorshift32・種 41）の画素。ネイティブの examples/native.rs と同じ並び
export function makeImage(w, h) {
  const px = new Uint8Array(w * h * 4);
  let s = 41;
  for (let i = 0; i < px.length; i++) {
    s ^= s << 13; s >>>= 0;
    s ^= s >>> 17;
    s ^= s << 5; s >>>= 0;
    px[i] = i % 4 === 3 ? 255 : s & 0xff;
  }
  return px;
}

/// 突き合わせ用の FNV-1a
export function hash(px) {
  let h = 0x811c9dc5;
  for (let i = 0; i < px.length; i++) h = Math.imul(h ^ px[i], 0x01000193);
  return (h >>> 0).toString(16);
}
