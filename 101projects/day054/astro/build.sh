#!/bin/sh
# day20 の site/build.sh と同じ（B のビルド。day54 ステップ1）
# 毎回 releases/<時刻>/ に作り、成功した時だけ current を付け替える。
# astro build は最初に出力先を空にするので、dist/ に直接作ると、API が止まっている時に古いページまで消えた（day20 ステップ1）
set -eu
cd /site
mkdir -p releases
# 同時に1本だけ。10本を同時に走らせたら、同じ出力先に書き合って9本が失敗し、失敗した側の後片付けが
# 成功した版まで消して 404 になった（day20 ステップ3）。待っている間に来た分は、ビルドフックの側でまとめる
exec 9>releases/.lock
flock 9
# npm ci は node_modules を消して入れ直すので 8.9 秒かかった（ビルド本体は約2秒）。ロックファイルが変わった時だけやる（CI のキャッシュと同じ考え方）
if [ ! -f node_modules/.package-lock.json ] || [ package-lock.json -nt node_modules/.package-lock.json ]; then
  npm ci --no-audit --no-fund >/dev/null
fi
id=$(date +%Y%m%d-%H%M%S)-$$   # 秒が同じでも重ならないよう、プロセス番号を足す
trap 'rm -rf "releases/$id"' EXIT   # 失敗した時の作りかけを消す（成功したら下で trap を外す）
OUT_DIR="releases/$id" npx astro build
trap - EXIT
# current → releases/<時刻> のリンクを、別名で作ってから rename で置き換える（rename は一瞬で切り替わる）
ln -sfn "$id" releases/current.tmp
mv -T releases/current.tmp releases/current
# 古いものは 3 つだけ残す（戻す時に使う）
ls -1d releases/2* | head -n -3 | xargs -r rm -rf
echo "current -> $id"
