#!/bin/sh
# ステップ5: 広告の表示・rel の違う版を Lighthouse の SEO で採点する（プロキシと自己署名の証明書を通す）
set -e
for v in 1 2; do
  npx lighthouse "https://media.test/posts/beans/?v=$v" --quiet --output=json --output-path="lh/v$v.json" --only-categories=seo \
    --chrome-flags="--headless=new --proxy-server=http://127.0.0.1:8080 --ignore-certificate-errors"
done
node -e '
const fs = require("fs");
for (const v of [1, 2]) {
  const r = JSON.parse(fs.readFileSync(`lh/v${v}.json`));
  const refs = r.categories.seo.auditRefs.filter((a) => a.weight > 0);
  console.log(`v${v}`, { seo: r.categories.seo.score * 100, failed: refs.filter((a) => r.audits[a.id].score === 0).map((a) => a.id), audits: refs.map((a) => a.id).join(" ") });
}'
