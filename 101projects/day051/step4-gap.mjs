// 質問で HNSW が取り逃がした時、返ってきたものはどれだけ遠いか
import { readFileSync } from 'node:fs'
import pgvector from 'pgvector'
import { connect, embedder } from './lib.mjs'

const db = await connect()
const { embed } = await embedder()
const questions = JSON.parse(readFileSync(new URL('questions.json', import.meta.url))).map((q) => q.q)
const avg = (a) => a.reduce((x, y) => x + y, 0) / a.length
const top = async (v, ef) => {
  await db.query(ef ? `SET enable_indexscan = on; SET hnsw.ef_search = ${ef}` : 'SET enable_indexscan = off')
  const { rows } = await db.query('SELECT id, embedding <=> $1 d FROM items ORDER BY embedding <=> $1 LIMIT 10', [v])
  return rows
}
const near = [], spread = [], gap = [], best = []
const { rows: sample } = await db.query('SELECT embedding::text e FROM chunks ORDER BY md5(id::text) LIMIT 81')
const qs = []
for (const q of questions) qs.push(pgvector.toSql((await embed([`query: ${q}`]))[0]))
for (const [name, list] of [['質問', qs], ['チャンク', sample.map((r) => r.e)]]) {
  near.length = spread.length = gap.length = best.length = 0
  for (const v of list) {
    const t = await top(v, 0)
    const h = await top(v, 40)
    near.push(t[0].d)
    spread.push(t[9].d - t[0].d)
    gap.push(avg(h.map((r) => r.d)) - avg(t.map((r) => r.d)))
    best.push(h[0].id === t[0].id ? 1 : 0)
  }
  console.log(`${name}: 本当の1位の距離 ${avg(near).toFixed(3)}  1位と10位の差 ${avg(spread).toFixed(4)}  HNSW と全走査の平均距離の差 ${avg(gap).toFixed(4)}  1位が同じ ${(avg(best) * 100).toFixed(0)}%`)
}
await db.end()
