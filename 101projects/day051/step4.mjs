// 全走査と HNSW を比べる。正解は全走査の上位 10 件。M=8,16,32 で作り直して比べられる
import { readFileSync } from 'node:fs'
import pgvector from 'pgvector'
import { connect, embedder } from './lib.mjs'

const M = Number(process.env.M ?? 16)
const MEM = process.env.MEM ?? '900MB'
const db = await connect()
db.on('notice', (n) => console.log(`NOTICE: ${n.message}`))
const { embed } = await embedder()

const questions = JSON.parse(readFileSync(new URL('questions.json', import.meta.url))).map((q) => q.q)
const queries = []
for (const q of questions) queries.push(pgvector.toSql((await embed([`${process.env.QP ? "passage" : "query"}: ${q}`]))[0]))
const { rows: sample } = await db.query('SELECT embedding::text e FROM chunks ORDER BY md5(id::text) LIMIT 81')
queries.push(...sample.map((r) => r.e))

const stats = (ms) => {
  const s = [...ms].sort((a, b) => a - b)
  return `p50 ${s[s.length >> 1].toFixed(1)}ms  p95 ${s[Math.floor(s.length * 0.95)].toFixed(1)}ms`
}
const topOf = async (sql, v) => {
  const t0 = performance.now()
  const { rows } = await db.query(sql, [v])
  return { ids: rows.map((r) => r.id), ms: performance.now() - t0 }
}
const T = process.env.T ?? 'items'
const SQL = `SELECT id FROM ${T} ORDER BY embedding <=> $1 LIMIT 10`
const RARE = `SELECT id FROM items WHERE tag = 'rare' ORDER BY embedding <=> $1 LIMIT 10`

// 2回回して、2回目の時間を取る（1回目はキャッシュに載せる分）
const measure = async (sql) => {
  for (const v of queries) await topOf(sql, v)
  const out = []
  for (const v of queries) out.push(await topOf(sql, v))
  return out
}

await db.query(`DROP INDEX IF EXISTS ${T}_hnsw`)
await db.query('SET enable_indexscan = off')
const truth = await measure(SQL)
const truthRare = T === 'items' ? await measure(RARE) : []
console.log(`全走査 ${stats(truth.map((r) => r.ms))}`)
if (truthRare.length) console.log(`全走査 rare ${stats(truthRare.map((r) => r.ms))}  平均 ${(truthRare.reduce((a, r) => a + r.ids.length, 0) / truthRare.length).toFixed(1)} 件`)
await db.query('RESET enable_indexscan')

await db.query(`SET maintenance_work_mem = '${MEM}'`)
const t0 = performance.now()
await db.query(`CREATE INDEX ${T}_hnsw ON ${T} USING hnsw (embedding vector_cosine_ops) WITH (m = ${M}, ef_construction = 64)`)
const { rows: [s] } = await db.query(`SELECT pg_size_pretty(pg_table_size('${T}')) tbl, pg_size_pretty(pg_relation_size('${T}_hnsw')) idx`)
console.log(`m=${M} mem=${MEM} 作る時間 ${((performance.now() - t0) / 1000).toFixed(1)}s  テーブル ${s.tbl}  索引 ${s.idx}`)

const recall = (rs, tr) => rs.reduce((a, r, i) => a + r.ids.filter((id) => tr[i].ids.includes(id)).length, 0) / rs.reduce((a, _, i) => a + tr[i].ids.length, 0)
for (const ef of [10, 40, 100, 200]) {
  await db.query(`SET hnsw.ef_search = ${ef}`)
  const rs = await measure(SQL)
  const qs = rs.map((r) => r.ids.filter((id) => truth[rs.indexOf(r)].ids.includes(id)).length)
  const nq = questions.length
  const part = (a, b) => (recall(rs.slice(a, b), truth.slice(a, b)) * 100).toFixed(1)
  console.log(`ef_search=${String(ef).padEnd(3)} recall@10 ${(recall(rs, truth) * 100).toFixed(1)}%（質問 ${part(0, nq)}%・チャンク ${part(nq)}%）  0〜5件の問い ${qs.filter((n) => n <= 5).length}/${qs.length}  ${stats(rs.map((r) => r.ms))}`)
}

if (M === 16 && T === 'items') {
  await db.query('SET hnsw.ef_search = 40')
  await db.query('SET enable_seqscan = off') // 絞り込みでも索引を使わせる
  for (const mode of ['off', 'relaxed_order', 'strict_order']) {
    await db.query(`SET hnsw.iterative_scan = ${mode}`)
    const rs = await measure(RARE)
    const n = rs.reduce((a, r) => a + r.ids.length, 0) / rs.length
    console.log(`絞り込み 1% iterative_scan=${mode.padEnd(13)} 平均 ${n.toFixed(1)} 件  recall@10 ${(recall(rs, truthRare) * 100).toFixed(1)}%  ${stats(rs.map((r) => r.ms))}`)
  }
}
await db.end()
