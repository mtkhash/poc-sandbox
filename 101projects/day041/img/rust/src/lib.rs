// 画像の加工（ステップ2）。画素は RGBA の並び（1画素4バイト）。
// JS・Go と結果をバイト単位で突き合わせるため、整数だけで計算する。
use wasm_bindgen::prelude::*;

/// グレー: y = (77r + 150g + 29b + 128) >> 8。アルファはそのまま
pub fn gray_in_place(px: &mut [u8]) {
    for p in px.chunks_exact_mut(4) {
        let y = ((77 * p[0] as u32 + 150 * p[1] as u32 + 29 * p[2] as u32 + 128) >> 8) as u8;
        p[0] = y;
        p[1] = y;
        p[2] = y;
    }
}

/// 箱型のぼかしの1方向。len 個の画素が step バイトおきに並ぶ列を、src から dst へ
fn blur_line(src: &[u8], dst: &mut [u8], start: usize, step: usize, len: usize, r: usize) {
    let n = (2 * r + 1) as u32;
    let at = |i: isize| start + (i.clamp(0, len as isize - 1) as usize) * step;
    for c in 0..4 {
        let mut sum: u32 = 0;
        for k in -(r as isize)..=(r as isize) {
            sum += src[at(k) + c] as u32;
        }
        for i in 0..len as isize {
            dst[start + i as usize * step + c] = ((sum + n / 2) / n) as u8;
            sum += src[at(i + r as isize + 1) + c] as u32;
            sum -= src[at(i - r as isize) + c] as u32;
        }
    }
}

/// 箱型のぼかし（横 → 縦）。端は端の画素を繰り返す
pub fn blur_in_place(px: &mut [u8], w: usize, h: usize, r: usize) {
    let mut tmp = vec![0u8; px.len()];
    for y in 0..h {
        blur_line(px, &mut tmp, y * w * 4, 4, w, r);
    }
    for x in 0..w {
        blur_line(&tmp, px, x * 4, w * 4, h, r);
    }
}

// JS から呼ぶ口。Vec<u8> を受け取ると、つなぎの JS が画素を WASM のメモリへ写して持ち主ごと渡し、
// 返す Vec<u8> は JS の Uint8Array へ写し戻される（行きと帰りで2回コピー。ステップ3で減らす）
#[wasm_bindgen]
pub fn grayscale(mut px: Vec<u8>) -> Vec<u8> {
    gray_in_place(&mut px);
    px
}

#[wasm_bindgen]
pub fn blur(mut px: Vec<u8>, w: u32, h: u32, r: u32) -> Vec<u8> {
    blur_in_place(&mut px, w as usize, h as usize, r as usize);
    px
}

/// ステップ3: コピーしない口。画素の置き場を WASM のメモリに持ち、JS は ptr() の場所を
/// Uint8Array のビューとして直接読み書きする。置き場の持ち主は Buf（JS で free() すると解放）
#[wasm_bindgen]
pub struct Buf {
    px: Vec<u8>,
}

#[wasm_bindgen]
impl Buf {
    #[wasm_bindgen(constructor)]
    pub fn new(len: usize) -> Buf {
        Buf { px: vec![0; len] }
    }
    /// 置き場の先頭の位置（WASM のメモリの中のバイトの番地）
    pub fn ptr(&self) -> *const u8 {
        self.px.as_ptr()
    }
    pub fn gray(&mut self) {
        gray_in_place(&mut self.px);
    }
    pub fn blur(&mut self, w: u32, h: u32, r: u32) {
        blur_in_place(&mut self.px, w as usize, h as usize, r as usize);
    }
}
