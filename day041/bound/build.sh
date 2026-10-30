#!/bin/sh
# 境界の測定用の Rust と Go の WASM を web/out/ に作る
set -e
cd "$(dirname "$0")"
out=../web/out
mkdir -p $out
(cd rust && cargo build -q --release --target wasm32-unknown-unknown)
wasm-bindgen --target web --out-dir $out/bound rust/target/wasm32-unknown-unknown/release/bound.wasm
(cd go && GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o ../$out/bound.wasm .)
ls -l $out/bound/bound_bg.wasm $out/bound.wasm | awk '{print $9, $5}'
