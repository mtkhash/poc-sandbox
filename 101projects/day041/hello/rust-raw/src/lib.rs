// wasm-bindgen を使わない最小の WASM。数（i32）だけを受け渡す
#[unsafe(no_mangle)]
pub extern "C" fn add(a: i32, b: i32) -> i32 {
    a + b
}
