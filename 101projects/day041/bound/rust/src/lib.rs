// ステップ3: JS との境界の1回あたりの重さを測る口と、p5 の形の描画（円を n 個）
use wasm_bindgen::prelude::*;
use web_sys::CanvasRenderingContext2d;

/// 数だけ: 境界で写すものがない
#[wasm_bindgen]
pub fn add(a: i32, b: i32) -> i32 {
    a + b
}

/// 文字列: つなぎの JS が UTF-16 → UTF-8 にして WASM のメモリへ写す
#[wasm_bindgen]
pub fn str_len(s: &str) -> usize {
    s.len()
}

/// DOM: 1つの要素ごとに document.createElement・textContent・appendChild を JS 経由で呼ぶ
#[wasm_bindgen]
pub fn make_divs(parent: &web_sys::Element, n: u32) {
    let doc = web_sys::window().unwrap().document().unwrap();
    for i in 0..n {
        let div = doc.create_element("div").unwrap();
        div.set_text_content(Some(&format!("item {i}")));
        parent.append_child(&div).unwrap();
    }
}

/// 円の並び（xorshift32・種 7）。JS・Go と同じ順に同じ円を出す
struct Circles {
    s: u32,
}

impl Iterator for Circles {
    type Item = (i32, i32, i32, usize);
    fn next(&mut self) -> Option<Self::Item> {
        let mut r = || {
            self.s ^= self.s << 13;
            self.s ^= self.s >> 17;
            self.s ^= self.s << 5;
            self.s
        };
        Some(((r() % 800) as i32, (r() % 600) as i32, 5 + (r() % 16) as i32, (r() % 4) as usize))
    }
}

const COLORS: [&str; 4] = ["#e66", "#69f", "#6c6", "#fc3"];
const RGB: [[u8; 3]; 4] = [[0xee, 0x66, 0x66], [0x66, 0x99, 0xff], [0x66, 0xcc, 0x66], [0xff, 0xcc, 0x33]];

/// p5 の形: 円1つごとに Canvas の API（fillStyle・beginPath・arc・fill）を JS 経由で呼ぶ
#[wasm_bindgen]
pub fn draw_canvas(ctx: &CanvasRenderingContext2d, n: u32) {
    ctx.set_fill_style_str("#fff");
    ctx.fill_rect(0.0, 0.0, 800.0, 600.0);
    for (x, y, r, c) in (Circles { s: 7 }).take(n as usize) {
        ctx.set_fill_style_str(COLORS[c]);
        ctx.begin_path();
        ctx.arc(x as f64, y as f64, r as f64, 0.0, std::f64::consts::TAU).unwrap();
        ctx.fill();
    }
}

/// 自分の画素の箱に描き、JS は ptr() の場所を putImageData で1回だけ写す（ぼかしの縁なし）
#[wasm_bindgen]
pub struct Raster {
    px: Vec<u8>,
}

#[wasm_bindgen]
impl Raster {
    #[wasm_bindgen(constructor)]
    pub fn new() -> Raster {
        Raster { px: vec![255; 800 * 600 * 4] }
    }
    pub fn ptr(&self) -> *const u8 {
        self.px.as_ptr()
    }
    pub fn draw(&mut self, n: u32) {
        self.px.fill(255);
        for (cx, cy, r, c) in (Circles { s: 7 }).take(n as usize) {
            for dy in -r..=r {
                let y = cy + dy;
                if !(0..600).contains(&y) {
                    continue;
                }
                let dx = ((r * r - dy * dy) as f64).sqrt() as i32;
                for x in (cx - dx).max(0)..=(cx + dx).min(799) {
                    let i = (y as usize * 800 + x as usize) * 4;
                    self.px[i..i + 3].copy_from_slice(&RGB[c]);
                }
            }
        }
    }
}

impl Default for Raster {
    fn default() -> Self {
        Self::new()
    }
}
