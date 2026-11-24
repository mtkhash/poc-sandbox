// 27 問を BM25・kNN・ES の RRF・アプリの RRF で検索して比べる（day65 ステップ2）
// 文書の単位で数える（同じ文書の2つ目以降のチャンクは飛ばす）
import { readFileSync } from 'node:fs'
import { embedder } from '../day051/lib.mjs'
import { normalize } from './docs.mjs'
import { bm25, knn, rrf, search, appRrf } from './es.mjs'

const questions = JSON.parse(readFileSync(new URL('./questions.json', import.meta.url)))
const { embed } = await embedder()
const docsOf = (hits) => [...new Set(hits.map((h) => h._source.doc_id))]
const rankOf = (docs, want) => { const i = docs.findIndex((d) => want.includes(d)); return i < 0 ? null : i + 1 }

const methods = {
  BM25: async (q) => search(bm25(q)),
  kNN: async (q, v) => search(knn(v)),
  'RRF（ES）': async (q, v) => search(rrf(q, v)),
  'RRF（アプリ）': async (q, v) => {
    const [a, b] = await Promise.all([search(bm25(q)), search(knn(v))])
    return { hits: appRrf([a.hits, b.hits]), ms: Math.max(a.ms, b.ms) }
  },
}

// 1 回目は温める
const v0 = (await embed(['query: 温める']))[0]
for (const fn of Object.values(methods)) await fn('温める', v0).catch(() => {})

const res = {}
let same = 0
const misses = []
const embedMs = []
for (const item of questions) {
  const q = normalize(item.q)
  const t = performance.now()
  const v = (await embed([`query: ${q}`]))[0]
  embedMs.push(performance.now() - t)
  const top = {}
  for (const [name, fn] of Object.entries(methods)) {
    let r
    try { r = await fn(q, v) } catch (e) { res[name] = { error: e.message }; continue }
    if (res[name]?.error) continue
    top[name] = r.hits.slice(0, 5).map((h) => h._id).join(',')
    const docs = docsOf(r.hits)
    const rank = rankOf(docs, item.docs)
    const s = (res[name] ??= { ms: [], by: {} })
    s.ms.push(r.ms)
    const b = (s.by[item.type] ??= { n: 0, hit5: 0, hit1: 0, rr: 0 })
    b.n++; if (rank === 1) b.hit1++; if (rank && rank <= 5) b.hit5++; b.rr += rank ? 1 / rank : 0
    if (rank !== 1) misses.push({ 方法: name, 問い: item.q, 順位: rank ?? '50件になし', '1位': docs[0] })
  }
  if (top['RRF（ES）'] === top['RRF（アプリ）']) same++
}
const med = (a) => a.sort((x, y) => x - y)[a.length >> 1].toFixed(1)
const rows = {}
for (const [name, s] of Object.entries(res)) {
  if (s.error) { rows[name] = { エラー: s.error }; continue }
  const row = {}
  let n = 0, hit = 0, hit1 = 0, rr = 0
  for (const [type, b] of Object.entries(s.by)) { row[`${type}（${b.n}問）hit@1`] = `${b.hit1}/${b.n}`; n += b.n; hit1 += b.hit1; hit += b.hit5; rr += b.rr }
  rows[name] = { ...row, 'hit@1': `${Math.round(100 * hit1 / n)}%`, 'recall@5': `${Math.round(100 * hit / n)}%`, MRR: (rr / n).toFixed(2), '時間（中央 ms）': med(s.ms) }
}
console.table(rows)
console.log('埋め込み（中央 ms）:', med(embedMs), ' ES とアプリの RRF で上位5チャンクが同じ:', `${same}/${questions.length}`)
console.table(misses)
