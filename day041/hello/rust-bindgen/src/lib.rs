// wasm-bindgen で文字列を受け渡す最小の WASM。境界のコピーは生成される JS が受け持つ
use wasm_bindgen::prelude::*;

#[wasm_bindgen]
pub fn greet(name: &str) -> String {
    format!("Hello, {name}!")
}
