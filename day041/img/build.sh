#!/bin/sh
# Rust と Go の WASM を作り、web/out/ に置く
set -e
cd "$(dirname "$0")"
out=../web/out
mkdir -p $out
(cd rust && cargo build -q --release --target wasm32-unknown-unknown)
wasm-bindgen --target web --out-dir $out/rust rust/target/wasm32-unknown-unknown/release/imgwasm.wasm
(cd go && GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o ../$out/img.wasm .)
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" $out/
ls -l $out/rust/imgwasm_bg.wasm $out/img.wasm | awk '{print $9, $5}'
