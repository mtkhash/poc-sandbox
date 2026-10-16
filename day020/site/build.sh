#!/bin/sh
# 毎回 releases/<時刻>/ に作り、成功した時だけ current を付け替える。
# astro build は最初に出力先を空にするので、dist/ に直接作ると、API が止まっている時に古いページまで消えた（ステップ1）
set -eu
cd /site
npm ci --no-audit --no-fund >/dev/null
id=$(date +%Y%m%d-%H%M%S)
trap 'rm -rf "releases/$id"' EXIT   # 失敗した時の作りかけを消す（成功したら下で trap を外す）
OUT_DIR="releases/$id" npx astro build
trap - EXIT
# current → releases/<時刻> のリンクを、別名で作ってから rename で置き換える（rename は一瞬で切り替わる）
ln -sfn "$id" releases/current.tmp
mv -T releases/current.tmp releases/current
# 古いものは 3 つだけ残す（戻す時に使う）
ls -1d releases/2* | head -n -3 | xargs -r rm -rf
echo "current -> $id"
