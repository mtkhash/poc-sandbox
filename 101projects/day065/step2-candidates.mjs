// num_candidates を変えて、HNSW の上位10チャンクが総当たりと同じになる問いの数を数える（day65 ステップ2）
import { readFileSync } from 'node:fs'
import { embedder } from '../day051/lib.mjs'
import { normalize } from './docs.mjs'
import { search } from './es.mjs'

const questions = JSON.parse(readFileSync(new URL('./questions.json', import.meta.url)))
const { embed } = await embedder()
const vecs = await embed(questions.map((q) => `query: ${normalize(q.q)}`))
const exact = []
for (const v of vecs) {
  const r = await search({ size: 10, query: { script_score: { query: { match_all: {} }, script: { source: "cosineSimilarity(params.v, 'embedding') + 1.0", params: { v } } } } })
  exact.push(r.hits.map((h) => h._id))
}
const rows = {}
for (const nc of [50, 100, 200, 500, 1000, 2000]) {
  let top1 = 0, recall = 0, ms = []
  for (const [i, v] of vecs.entries()) {
    const r = await search({ knn: { field: 'embedding', query_vector: v, k: 10, num_candidates: nc }, size: 10 })
    const ids = r.hits.map((h) => h._id)
    if (ids[0] === exact[i][0]) top1++
    recall += ids.filter((id) => exact[i].includes(id)).length / 10
    ms.push(r.took)
  }
  rows[nc] = { '1位が総当たりと同じ': `${top1}/${vecs.length}`, '上位10の再現率': `${Math.round(100 * recall / vecs.length)}%`, 'ES の took（中央 ms）': ms.sort((a, b) => a - b)[ms.length >> 1] }
}
console.table(rows)
