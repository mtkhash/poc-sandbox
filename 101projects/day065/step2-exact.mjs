// kNN（HNSW）が取り逃がしたのか、e5 がそもそも遠いとみているのかを、全件の総当たりと比べる（day65 ステップ2）
import { readFileSync } from 'node:fs'
import { embedder } from '../day051/lib.mjs'
import { normalize } from './docs.mjs'
import { knn, search } from './es.mjs'

const questions = JSON.parse(readFileSync(new URL('./questions.json', import.meta.url)))
const { embed } = await embedder()
const docRank = (hits, want) => { const d = [...new Set(hits.map((h) => h._source.doc_id))]; const i = d.findIndex((x) => want.includes(x)); return i < 0 ? null : i + 1 }
const rows = []
let same = 0
for (const item of questions) {
  const v = (await embed([`query: ${normalize(item.q)}`]))[0]
  const a = await search(knn(v))
  const exact = await search({ size: 2000, query: { script_score: { query: { match_all: {} }, script: { source: "cosineSimilarity(params.v, 'embedding') + 1.0", params: { v } } } } })
  if (a.hits.slice(0, 10).map((h) => h._id).join() === exact.hits.slice(0, 10).map((h) => h._id).join()) same++
  rows.push({ 問い: item.q, 'HNSW の順位': docRank(a.hits, item.docs) ?? '50件になし', '総当たりの順位': docRank(exact.hits, item.docs), '総当たりで正解の前にある Wiki のチャンク': exact.hits.findIndex((h) => item.docs.includes(h._source.doc_id)) })
}
console.table(rows)
console.log('上位10チャンクが HNSW と総当たりで同じ:', `${same}/${questions.length}`)
