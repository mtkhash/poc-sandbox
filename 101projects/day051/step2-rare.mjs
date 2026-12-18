// 本文の1チャンクにしか出てこない識別子を無作為に選び、それで探せるかを見る（題・見出しの語は除く）
import pgvector from 'pgvector'
import { connect, embedder } from './lib.mjs'

const db = await connect()
const { embed } = await embedder()
const { rows: chunks } = await db.query('SELECT id, day, title, heading, body FROM chunks')
const where = new Map()
for (const c of chunks) {
  for (const w of new Set(c.body.match(/[A-Za-z_][A-Za-z0-9_.-]{5,}[A-Za-z0-9]/g) ?? [])) {
    (where.get(w) ?? where.set(w, []).get(w)).push(c)
  }
}
const rare = [...where].filter(([w, cs]) => cs.length === 1 && !`${cs[0].title} ${cs[0].heading}`.includes(w))
let seed = 51
const rnd = () => (seed = (seed * 1664525 + 1013904223) % 2 ** 32) / 2 ** 32
const picked = rare.map((x) => [rnd(), x]).sort((a, b) => a[0] - b[0]).slice(0, 50).map((x) => x[1])
console.log(`候補 ${rare.length} 語から ${picked.length} 語`)
const TEXT = `title || ' ' || heading || ' ' || body`
const tally = { trgm: { chunk: 0, day: 0, ms: 0 }, vector: { chunk: 0, day: 0, ms: 0 } }
const misses = []
for (const [w, [c]] of picked) {
  const [v] = await embed([`query: ${w}`])
  for (const [name, sql, p] of [
    ['trgm', `SELECT id, day FROM chunks ORDER BY word_similarity($1, ${TEXT}) DESC, id LIMIT 5`, w],
    ['vector', 'SELECT id, day FROM chunks ORDER BY embedding <=> $1 LIMIT 5', pgvector.toSql(v)],
  ]) {
    const t0 = performance.now()
    const { rows } = await db.query(sql, [p])
    tally[name].ms += performance.now() - t0
    if (rows.some((r) => r.id === c.id)) tally[name].chunk++
    else if (name === 'vector') misses.push(w)
    if (rows.some((r) => r.day === c.day)) tally[name].day++
  }
}
for (const [n, t] of Object.entries(tally)) console.log(n, `同じチャンク ${t.chunk}/${picked.length}  同じ day ${t.day}/${picked.length}  DB ${(t.ms / picked.length).toFixed(1)}ms`)
console.log('vector が外した語の例:', misses.slice(0, 14).join(' '))
await db.end()
