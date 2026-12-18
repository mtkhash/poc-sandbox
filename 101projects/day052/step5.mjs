// 書いてから検索に出るまでの遅れ、URL を ID にした時の重複、更新の中身を測る
import pg from 'pg'
import { SOLR, ES, chunks, json, solrOptimize } from './lib.mjs'

const db = new pg.Client({ connectionString: 'postgres://app:app@127.0.0.1:5452/search' })
await db.connect()
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const med = (a) => [...a].sort((x, y) => x - y)[a.length >> 1]
const esHits = async (index, word) => (await json(`${ES}/${index}/_search`, { size: 0, track_total_hits: true, query: { match: { body: word } } })).hits.total.value
const solrHits = async (word) => (await json(`${SOLR}/select?${new URLSearchParams({ q: `body:${word}`, rows: 0 })}`, undefined, 'GET')).response.numFound
const until = async (found, limit = 20000) => {
  const t0 = performance.now()
  while (performance.now() - t0 < limit) {
    if (await found()) return performance.now() - t0
    await sleep(10)
  }
  return null
}
const word = (s) => `zq${s}${Math.random().toString(36).slice(2, 10).replace(/\d/g, 'x')}`

// --- 反映の遅れ
const esMs = []
await esHits('chunks', 'day')
for (let i = 0; i < 5; i++) {
  const w = word('es')
  await json(`${ES}/chunks/_doc/lag-${i}`, { body: w, title: 'lag', heading: 'lag', day: 'lag', source: 'lag', version: 'none' }, 'PUT')
  esMs.push(await until(async () => (await esHits('chunks', w)) > 0))
}
console.log(`ES 検索し続けている時 ${esMs.map((m) => m?.toFixed(0)).join(' ')}ms  中央値 ${med(esMs).toFixed(0)}ms`)

await sleep(40000) // 30 秒以上検索しない
{
  const w = word('idle')
  await json(`${ES}/chunks/_doc/lag-idle`, { body: w, title: 'lag', heading: 'lag', day: 'lag', source: 'lag', version: 'none' }, 'PUT')
  await sleep(3000) // refresh の間隔の 1 秒より長く待つ
  const t0 = performance.now()
  const n = await esHits('chunks', w)
  console.log(`ES 40 秒静かな後: 書いて 3 秒後の最初の検索 ${(performance.now() - t0).toFixed(0)}ms  ${n} 件`)
}

const solrMs = []
for (let i = 0; i < 5; i++) {
  const w = word('solr')
  await json(`${SOLR}/update`, [{ id: `lag-${i}`, body: w, day: 'lag', source: 'lag', version: 'none' }])
  solrMs.push(await until(async () => (await solrHits(w)) > 0))
}
console.log(`Solr 既定 ${solrMs.map((m) => m?.toFixed(0)).join(' ')}ms  中央値 ${med(solrMs).toFixed(0)}ms`)

const solrFast = []
for (let i = 0; i < 5; i++) {
  const w = word('solrfast')
  await json(`${SOLR}/update?commitWithin=100`, [{ id: `lagf-${i}`, body: w, day: 'lag', source: 'lag', version: 'none' }])
  solrFast.push(await until(async () => (await solrHits(w)) > 0))
}
console.log(`Solr commitWithin=100 ${solrFast.map((m) => m?.toFixed(0)).join(' ')}ms  中央値 ${med(solrFast).toFixed(0)}ms`)

const pgMs = []
for (let i = 0; i < 5; i++) {
  const w = word('pg')
  const t0 = performance.now()
  await db.query(`INSERT INTO facet (id, source, day, version, body) VALUES ($1, 'lag', 'lag', 'none', $2)`, [900000 + i, w])
  const { rows } = await db.query(`SELECT count(*)::int c FROM facet WHERE body ILIKE $1`, [`%${w}%`])
  pgMs.push(performance.now() - t0)
  if (rows[0].c !== 1) console.log('PG 見つからない')
}
console.log(`PostgreSQL 書いてすぐ検索（往復込み）中央値 ${med(pgMs).toFixed(1)}ms  ヒット 1 件`)

// --- URL が変わった時
const page = (id, url, w) => json(`${ES}/chunks/_doc/${encodeURIComponent(id)}?refresh=true`, { body: w, title: url, heading: url, day: 'url', source: 'url', version: 'none' }, 'PUT')
const w1 = word('stable')
await page('page-1', '/old/a', w1)
await page('page-1', '/new/a', w1)
console.log(`変わらない ID: ${await esHits('chunks', w1)} 件`)
const w2 = word('url')
await page('/old/a', '/old/a', w2)
await page('/new/a', '/new/a', w2)
console.log(`URL が ID: ${await esHits('chunks', w2)} 件`)
await fetch(`${ES}/chunks/_doc/${encodeURIComponent('/old/a')}?refresh=true`, { method: 'DELETE' })
console.log(`旧 URL を消した後: ${await esHits('chunks', w2)} 件`)

// --- 更新の中身（10 万本のうち 2,000 本。フォルダ名の変更を想定）
const docs = chunks()
const COPIES = Math.ceil(100000 / docs.length)
const updates = docs.flatMap((d) => Array.from({ length: COPIES }, (_, c) => ({ ...d, id: `${c}-${d.id}`, folder: '/new/' }))).slice(0, 2000)
const esStat = async () => {
  const s = (await json(`${ES}/big/_stats/store,docs,segments`, undefined, 'GET'))._all.primaries
  return `本数 ${s.docs.count}・削除の印 ${s.docs.deleted}・部品 ${s.segments.count}・${(s.store.size_in_bytes / 1048576).toFixed(1)}MB`
}
const solrStat = async () => {
  const c = (await json(`${SOLR.replace('/chunks', '')}/admin/cores?action=STATUS&core=chunks`, undefined, 'GET')).status.chunks.index
  return `本数 ${c.numDocs}・削除の印 ${c.deletedDocs}・部品 ${c.segmentCount}・${c.size}`
}
console.log(`ES 更新前 ${await esStat()}`)
let t = performance.now()
const body = updates.map((d) => `${JSON.stringify({ index: { _index: 'big', _id: d.id } })}\n${JSON.stringify(d)}\n`).join('')
await fetch(`${ES}/_bulk`, { method: 'POST', headers: { 'content-type': 'application/x-ndjson' }, body })
await fetch(`${ES}/big/_refresh`, { method: 'POST' })
console.log(`ES 2,000 本の更新 ${(performance.now() - t).toFixed(0)}ms  更新後 ${await esStat()}`)
await fetch(`${ES}/big/_forcemerge?max_num_segments=1`, { method: 'POST' })
console.log(`ES マージ後 ${await esStat()}`)

console.log(`Solr 更新前 ${await solrStat()}`)
t = performance.now()
await json(`${SOLR}/update?commit=true`, updates.map(({ folder, ...d }) => d))
console.log(`Solr 2,000 本の更新 ${(performance.now() - t).toFixed(0)}ms  更新後 ${await solrStat()}`)
await solrOptimize()
console.log(`Solr マージ後 ${await solrStat()}`)
await db.end()
