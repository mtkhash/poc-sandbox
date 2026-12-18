// 実チャンクのベクトルにノイズを足して items に水増しする。1% に tag = 'rare' を付ける
import { connect } from './lib.mjs'

const N = Number(process.env.N ?? 100000)
const NOISE = Number(process.env.NOISE ?? 0.35) // 元との距離が約 0.06、同じ元の2本が約 0.11 になる（実データの平均 0.13 に近い）
let seed = 51
const rnd = () => (seed = (seed * 1664525 + 1013904223) % 2 ** 32) / 2 ** 32
const gauss = () => Math.sqrt(-2 * Math.log(1 - rnd())) * Math.cos(2 * Math.PI * rnd())

const db = await connect()
const { rows } = await db.query('SELECT embedding::text e FROM chunks')
const base = rows.map((r) => JSON.parse(r.e))
await db.query('DROP TABLE IF EXISTS items')
await db.query('CREATE TABLE items (id serial PRIMARY KEY, tag text NOT NULL, embedding vector(384) NOT NULL)')

const t0 = performance.now()
for (let i = 0; i < N; i += 2000) {
  const tags = []
  const vecs = []
  for (let j = i; j < Math.min(i + 2000, N); j++) {
    const b = base[Math.floor(rnd() * base.length)]
    const n = b.map(() => gauss())
    const nn = Math.hypot(...n)
    const v = b.map((x, k) => x + (n[k] / nn) * NOISE)
    const vn = Math.hypot(...v)
    vecs.push(`[${v.map((x) => (x / vn).toFixed(6)).join(',')}]`)
    tags.push(rnd() < 0.01 ? 'rare' : 'common')
  }
  await db.query('INSERT INTO items (tag, embedding) SELECT t, e::vector FROM unnest($1::text[], $2::text[]) AS u(t, e)', [tags, vecs])
}
await db.query('ANALYZE items')
const { rows: [r] } = await db.query(`SELECT count(*)::int n, count(*) FILTER (WHERE tag = 'rare')::int rare, pg_size_pretty(pg_total_relation_size('items')) size FROM items`)
console.log(r, `${((performance.now() - t0) / 1000).toFixed(1)}s`)
await db.end()
