#!/bin/sh
# いま配っている版（releases/current）を、そのまま Cloudflare Pages に上げる（ビルドは手元。Pages のビルドは使わない）。
# トークンは環境変数 CLOUDFLARE_API_TOKEN・CLOUDFLARE_ACCOUNT_ID で受け取る（権限は Account - Cloudflare Pages - Edit だけ）
set -eu
cd /site
PROJECT=${PAGES_PROJECT:-day20-bbs}
if ! npx wrangler pages project list 2>/dev/null | grep -q " $PROJECT "; then
  npx wrangler pages project create "$PROJECT" --production-branch main
fi
dir="releases/$(readlink releases/current)"
echo "deploy $dir ($(find "$dir" -type f | wc -l) files)"
npx wrangler pages deploy "$dir" --project-name "$PROJECT" --branch "${BRANCH:-main}" --commit-dirty=true
