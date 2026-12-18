#!/bin/sh
# ステップ5: Lighthouse（モバイルの既定。遅い 4G・CPU 4 倍を計算で真似る）を A・B で 3 回ずつ
# CHROME_PATH は Playwright の Chromium など
set -e
mkdir -p lh
for site in A:4321 B:4322; do
  name=${site%%:*}; port=${site##*:}
  for i in 1 2 3; do
    npx lighthouse "http://127.0.0.1:$port/posts/water/" --quiet --output=json --output-path="lh/$name${LH_TAG:-}-$i.json" \
      --only-categories=seo,performance --chrome-flags="--headless=new" ${LH_FLAGS:-}
  done
done
node -e '
const fs = require("fs");
const med = (a) => a.sort((x, y) => x - y)[1];
for (const s of ["A", "B"]) {
  const r = [1, 2, 3].map((i) => JSON.parse(fs.readFileSync(`lh/${s}${process.env.LH_TAG || ""}-${i}.json`)));
  const a = (id) => med(r.map((x) => x.audits[id].numericValue));
  const failed = Object.entries(r[0].audits).filter(([id, v]) => r[0].categories.seo.auditRefs.some((ref) => ref.id === id && ref.weight > 0) && v.score === 0).map(([id]) => id);
  console.log(s, { seo: med(r.map((x) => x.categories.seo.score * 100)), perf: med(r.map((x) => x.categories.performance.score * 100)),
    FCP: Math.round(a("first-contentful-paint")), LCP: Math.round(a("largest-contentful-paint")), TBT: Math.round(a("total-blocking-time")), CLS: a("cumulative-layout-shift"),
    bytes: r[0].audits["total-byte-weight"].numericValue, seoFailed: failed });
}'
