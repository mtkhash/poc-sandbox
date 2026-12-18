// ファセットを比べる。語を探して、day・source・version ごとの件数も出す1回の画面
// step3.mjs の後に動かす（big・Solr の chunks に 10 万本がある状態）
import pg from 'pg'
import { SOLR, ES, json } from './lib.mjs'

const db = new pg.Client({ connectionString: 'postgres://app:app@127.0.0.1:5452/search' })
await db.connect()
await db.query(`DROP TABLE IF EXISTS facet`)
await db.query(`CREATE TABLE facet AS SELECT s * 10000 + b.id AS id, b.source, b.day, b.version, b.body FROM small_bigram b, generate_series(1, 68) s`)
await db.query(`CREATE INDEX facet_trgm ON facet USING gin (body gin_trgm_ops)`)
await db.query('ANALYZE facet')
await db.query(`SET enable_seqscan = off`)

const F = ['day', 'source', 'version']
const words = ['検索', '判定', 'リセット', 'ページ', 'タイムライン', 'Patroni', 'strace', 'nextCursor']
const count = (rows, k) => Object.fromEntries(rows.map((r) => [r[k], r.c]))

const sql = {
  // 項目ごとに検索し直す
  '3回の GROUP BY': async (w) => {
    const out = {}
    for (const f of F) {
      const where = w ? `WHERE body ILIKE $1` : ''
      const { rows } = await db.query(`SELECT ${f}, count(*)::int c FROM facet ${where} GROUP BY 1`, w ? [`%${w}%`] : [])
      out[f] = count(rows, f)
    }
    return out
  },
  // 候補を一度だけ取る
  CTE: async (w) => {
    const where = w ? `WHERE body ILIKE $1` : ''
    const { rows } = await db.query(`WITH hit AS MATERIALIZED (SELECT day, source, version FROM facet ${where})
      SELECT 'day' f, day v, count(*)::int c FROM hit GROUP BY 2
      UNION ALL SELECT 'source', source, count(*)::int FROM hit GROUP BY 2
      UNION ALL SELECT 'version', version, count(*)::int FROM hit GROUP BY 2`, w ? [`%${w}%`] : [])
    const out = { day: {}, source: {}, version: {} }
    for (const r of rows) out[r.f][r.v] = r.c
    return out
  },
}
const solr = async (w) => {
  const u = new URLSearchParams({ q: w ? `body:(${w})` : '*:*', 'q.op': 'AND', rows: 5, fl: 'id', facet: 'true', 'facet.limit': 100, 'facet.mincount': 1 })
  for (const f of F) u.append('facet.field', f)
  const r = await json(`${SOLR}/select?${u}`, undefined, 'GET')
  return Object.fromEntries(F.map((f) => {
    const a = r.facet_counts.facet_fields[f]
    return [f, Object.fromEntries(a.flatMap((v, i) => (i % 2 ? [] : [[v, a[i + 1]]])))]
  }))
}
const es = async (w) => {
  const r = await json(`${ES}/big/_search`, {
    size: 5, _source: false, track_total_hits: true,
    query: w ? { match: { body: { query: w, operator: 'and' } } } : { match_all: {} },
    aggs: Object.fromEntries(F.map((f) => [f, { terms: { field: f, size: 100 } }])),
  })
  return Object.fromEntries(F.map((f) => [f, Object.fromEntries(r.aggregations[f].buckets.map((b) => [b.key, b.doc_count]))]))
}
const runners = { ...sql, Solr: solr, Elasticsearch: es }
const sum = (o) => Object.values(o.source).reduce((a, b) => a + b, 0)

for (const [name, run] of Object.entries(runners)) {
  const first = []
  const again = []
  for (const w of words) {
    let t = performance.now()
    const a = await run(w)
    first.push(performance.now() - t)
    t = performance.now()
    await run(w)
    again.push(performance.now() - t)
    run.total = { ...run.total, [w]: sum(a) }
  }
  const med = (a) => [...a].sort((x, y) => x - y)[a.length >> 1].toFixed(1)
  let t = performance.now()
  const all = await run(null)
  const a1 = performance.now() - t
  t = performance.now()
  const all2 = await run(null)
  const a2 = performance.now() - t
  console.log(`${name.padEnd(14)} 語あり 1回目 ${med(first)}ms 2回目 ${med(again)}ms  全件 1回目 ${a1.toFixed(0)}ms 2回目 ${a2.toFixed(0)}ms  総数 ${sum(all2)}  ${JSON.stringify(all2.source)}  day数 ${Object.keys(all2.day).length}`)
  console.log(`  候補 ${JSON.stringify(run.total)}`)
  run.all = all2
}
const same = JSON.stringify(Object.entries(runners.Solr.all.day).sort()) === JSON.stringify(Object.entries(runners.Elasticsearch.all.day).sort())
console.log(`全件の day の件数: Solr と ES が同じ ${same}`)
await db.end()
