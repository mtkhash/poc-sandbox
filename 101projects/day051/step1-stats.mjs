// 見出しだけで切った時のトークン数と、テーブルの大きさ
import { connect, embedder } from './lib.mjs'
import { loadChunks, passageOf } from './chunk.mjs'

const { tokens } = await embedder()
const pct = (s, p) => s[Math.floor(s.length * p)]
const show = (name, chunks) => {
  const t = chunks.map((c) => tokens(`passage: ${passageOf(c)}`)).sort((a, b) => a - b)
  const over = t.filter((n) => n > 512)
  const lost = over.reduce((a, n) => a + n - 512, 0) / t.reduce((a, n) => a + n, 0)
  console.log(name, { n: t.length, p50: pct(t, 0.5), p95: pct(t, 0.95), max: t.at(-1), over512: over.length, overPct: +(over.length / t.length * 100).toFixed(1), lostTokensPct: +(lost * 100).toFixed(1) })
}
show('h2 だけ', loadChunks({ maxChars: 1e9, depth: 2 }))
show('h2+h3', loadChunks({ maxChars: 1e9, depth: 3 }))
show('500字まで', loadChunks({ maxChars: 500, depth: 3 }))

const db = await connect()
const { rows: [r] } = await db.query(`SELECT count(*)::int n,
  pg_size_pretty(pg_table_size('chunks')) table_size,
  pg_size_pretty(pg_total_relation_size('chunks')) total,
  pg_size_pretty(sum(pg_column_size(embedding))) vectors,
  pg_size_pretty(sum(pg_column_size(body))) bodies,
  avg(pg_column_size(embedding))::int vec_bytes FROM chunks`)
console.log(r)
await db.end()
