// PostgreSQL の索引（GIN + pg_trgm・PGroonga）を、検索の質（1,477 本）と速さ（10 万行）で比べる
import { readFileSync } from 'node:fs'
import pg from 'pg'
import { SOLR, ES, chunks, json, solrOptimize } from './lib.mjs'

const db = new pg.Client({ connectionString: 'postgres://app:app@127.0.0.1:5452/search' })
await db.connect()
await db.query('CREATE EXTENSION IF NOT EXISTS pgroonga; CREATE EXTENSION IF NOT EXISTS pg_trgm')
const docs = chunks()
const questions = JSON.parse(readFileSync(new URL('../day051/questions.json', import.meta.url)))
const byId = new Map(docs.map((d) => [Number(d.id), d]))
const secs = (t) => ((performance.now() - t) / 1000).toFixed(1)
const COLS = `id int, source text, day text, version text, title text, heading text, body text, txt text`

const fill = async (t) => {
  await db.query(`DROP TABLE IF EXISTS ${t}; CREATE TABLE ${t} (${COLS})`)
  for (let i = 0; i < docs.length; i += 200) {
    const part = docs.slice(i, i + 200)
    await db.query(`INSERT INTO ${t} SELECT * FROM jsonb_to_recordset($1::jsonb) AS x(${COLS})`,
      [JSON.stringify(part.map((d) => ({ ...d, id: Number(d.id), txt: `${d.title} ${d.heading} ${d.body}` })))])
  }
}

// --- 検索の質（1,477 本）
await fill('small_bigram')
await fill('small_mecab')
await db.query(`CREATE INDEX ON small_bigram USING pgroonga (txt)`)
await db.query(`CREATE INDEX ON small_mecab USING pgroonga (txt) WITH (tokenizer = 'TokenMecab')`)
await db.query(`CREATE INDEX small_trgm ON small_bigram USING gin (txt gin_trgm_ops)`)

const hit = (q, r) => q.days
  ? q.days.includes(r.day)
  : r.source === q.source && (!q.version || r.version === q.version) && (!q.heading || new RegExp(q.heading).test(`${r.title} ${r.heading}`))
const engines = {
  pg_trgm: (q) => db.query(`SELECT id FROM small_bigram ORDER BY word_similarity($1, txt) DESC, id LIMIT 5`, [q]),
  'PGroonga 2文字': (q) => db.query(`SELECT id FROM small_bigram WHERE txt &@* $1 ORDER BY pgroonga_score(tableoid, ctid) DESC, id LIMIT 5`, [q]),
  'PGroonga MeCab': (q) => db.query(`SELECT id FROM small_mecab WHERE txt &@* $1 ORDER BY pgroonga_score(tableoid, ctid) DESC, id LIMIT 5`, [q]),
}
for (const [name, run] of Object.entries(engines)) {
  const kinds = {}
  for (const q of questions) {
    const rows = (await run(q.q)).rows.map((r) => byId.get(r.id))
    ;(kinds[q.kind] ??= []).push(rows.findIndex((r) => hit(q, r)) + 1)
  }
  const pct = (a) => `${Math.round(a.filter(Boolean).length / a.length * 100)}%`
  const mrr = (a) => (a.reduce((s, r) => s + (r ? 1 / r : 0), 0) / a.length).toFixed(2)
  console.log(`${name.padEnd(16)} 言い換え ${pct(kinds['言い換え'])}（MRR ${mrr(kinds['言い換え'])}） 固有名詞 ${pct(kinds['固有名詞'])} day33 ${pct(kinds.day33)}  順位 ${Object.values(kinds).flat().join(' ')}`)
}

// --- 速さと大きさ（10 万行）
const COPIES = Math.ceil(100000 / docs.length)
await db.query(`DROP TABLE IF EXISTS big; CREATE TABLE big AS SELECT s * 10000 + b.id AS id, b.day, b.txt FROM small_bigram b, generate_series(1, ${COPIES}) s`)
await db.query('ANALYZE big')
const size = async (rel) => (await db.query(`SELECT pg_size_pretty(pg_total_relation_size($1)) s`, [rel])).rows[0].s
const { rows: [{ n }] } = await db.query('SELECT count(*)::int n FROM big')
console.log(`\n${n} 行 テーブル ${await size('big')}`)

await db.query(`SET maintenance_work_mem = '512MB'`)
let t = performance.now()
await db.query('CREATE INDEX big_trgm ON big USING gin (txt gin_trgm_ops)')
console.log(`GIN 作成 ${secs(t)}s ${await size('big_trgm')}`)
t = performance.now()
await db.query('CREATE INDEX big_pgroonga ON big USING pgroonga (txt)')
console.log(`PGroonga 作成 ${secs(t)}s ${await size('big_pgroonga')}`)

const big = docs.flatMap((d) => Array.from({ length: COPIES }, (_, c) => ({ ...d, id: `${c}-${d.id}` })))
t = performance.now()
await fetch(`${ES}/big`, { method: 'DELETE' })
const text = { type: 'text', analyzer: 'kuromoji' }
await json(`${ES}/big`, { settings: { number_of_shards: 1, number_of_replicas: 0, refresh_interval: '-1' }, mappings: { properties: { title: text, heading: text, body: text, day: { type: 'keyword' }, source: { type: 'keyword' }, version: { type: 'keyword' } } } }, 'PUT')
for (let i = 0; i < big.length; i += 5000) {
  const body = big.slice(i, i + 5000).map((d) => `${JSON.stringify({ index: { _index: 'big', _id: d.id } })}\n${JSON.stringify(d)}\n`).join('')
  await fetch(`${ES}/_bulk`, { method: 'POST', headers: { 'content-type': 'application/x-ndjson' }, body })
}
await fetch(`${ES}/big/_refresh`, { method: 'POST' })
await fetch(`${ES}/big/_forcemerge?max_num_segments=1`, { method: 'POST' })
const st = await json(`${ES}/big/_stats/store,docs`, undefined, 'GET')
console.log(`ES 作成 ${secs(t)}s ${(st._all.primaries.store.size_in_bytes / 1048576).toFixed(0)}MB（${st._all.primaries.docs.count} 本）`)

t = performance.now()
await json(`${SOLR}/update?commit=true`, { delete: { query: '*:*' } })
for (let i = 0; i < big.length; i += 5000) await json(`${SOLR}/update`, big.slice(i, i + 5000))
await json(`${SOLR}/update?commit=true`, {})
await solrOptimize()
const solr = await json(`${SOLR.replace('/chunks', '')}/admin/cores?action=STATUS&core=chunks`, undefined, 'GET')
console.log(`Solr 作成 ${secs(t)}s ${solr.status.chunks.index.size}（${solr.status.chunks.index.numDocs} 本）`)

const words = ['パスキー', 'タイムライン', 'Patroni', 'strace', 'fingerprint', 'rows_affected', 'nextCursor', 'リセット', 'ページ', '検索', '判定']
const AND = (w) => ({ size: 0, track_total_hits: true, query: { match: { body: { query: w, operator: 'and' } } } })
const runners = {
  'ILIKE 索引なし': async (w) => (await db.query(`/*seq*/ SELECT count(*)::int c FROM big WHERE txt ILIKE $1`, [`%${w}%`])).rows[0].c,
  'GIN pg_trgm': async (w) => (await db.query(`SELECT count(*)::int c FROM big WHERE txt ILIKE $1`, [`%${w}%`])).rows[0].c,
  PGroonga: async (w) => (await db.query(`SELECT count(*)::int c FROM big WHERE txt &@ $1`, [w])).rows[0].c,
  ES: async (w) => (await json(`${ES}/big/_search`, AND(w))).hits.total.value,
  Solr: async (w) => (await json(`${SOLR}/select?${new URLSearchParams({ q: `body:(${w.replace(/[_]/g, ' ')})`, 'q.op': 'AND', rows: 0 })}`, undefined, 'GET')).response.numFound,
}
for (const [name, run] of Object.entries(runners)) {
  if (name === 'ILIKE 索引なし') await db.query('SET enable_bitmapscan = off; SET enable_indexscan = off; SET max_parallel_workers_per_gather = 0')
  else if (name === 'GIN pg_trgm') await db.query('RESET enable_bitmapscan; RESET enable_indexscan; RESET max_parallel_workers_per_gather; SET enable_seqscan = off')
  const line = []
  const ms = []
  for (const w of words) {
    await run(w)
    const t0 = performance.now()
    const c = await run(w)
    const m = performance.now() - t0
    ms.push(m)
    line.push(`${w}=${m.toFixed(0)}ms/${c}`)
  }
  ms.sort((a, b) => a - b)
  console.log(`${name.padEnd(12)} p50 ${ms[ms.length >> 1].toFixed(1)}ms  ${line.join(' ')}`)
}
await db.end()
