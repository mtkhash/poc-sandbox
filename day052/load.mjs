// 同じチャンクを Solr と Elasticsearch に入れ、時間と索引の大きさを見る
import { SOLR, ES, chunks, json } from './lib.mjs'

const docs = chunks()
const chars = docs.reduce((a, d) => a + Buffer.byteLength(d.body), 0)
console.log(`${docs.length} 本・本文 ${(chars / 1024).toFixed(0)}KB`)

// Solr: スキーマ API で項目を足す
const fields = (await json(`${SOLR}/schema/fields`, undefined, 'GET')).fields.map((f) => f.name)
for (const [name, type] of [['title', 'text_ja'], ['heading', 'text_ja'], ['body', 'text_ja'], ['day', 'string'], ['source', 'string'], ['version', 'string']]) {
  if (!fields.includes(name)) await json(`${SOLR}/schema`, { 'add-field': { name, type, stored: true } })
}
await json(`${SOLR}/update?commit=true`, { delete: { query: '*:*' } })
let t0 = performance.now()
await json(`${SOLR}/update?commit=true`, docs)
console.log(`Solr 投入 ${(performance.now() - t0).toFixed(0)}ms`)

// Elasticsearch: kuromoji の analyzer を指定して索引を作る
await fetch(`${ES}/chunks`, { method: 'DELETE' })
const text = { type: 'text', analyzer: 'kuromoji' }
await json(`${ES}/chunks`, {
  settings: { number_of_shards: 1, number_of_replicas: 0 },
  mappings: { properties: { title: text, heading: text, body: text, day: { type: 'keyword' }, source: { type: 'keyword' }, version: { type: 'keyword' } } },
}, 'PUT')
t0 = performance.now()
const bulk = docs.map((d) => `${JSON.stringify({ index: { _index: 'chunks', _id: d.id } })}\n${JSON.stringify(d)}\n`).join('')
const res = await fetch(`${ES}/_bulk?refresh=true`, { method: 'POST', headers: { 'content-type': 'application/x-ndjson' }, body: bulk })
const r = await res.json()
console.log(`ES 投入 ${(performance.now() - t0).toFixed(0)}ms  errors=${r.errors}`)
await json(`${SOLR}/update?optimize=true`, {})
await fetch(`${ES}/chunks/_forcemerge?max_num_segments=1`, { method: 'POST' })

const solr = await json(`${SOLR.replace('/chunks', '')}/admin/cores?action=STATUS&core=chunks`, undefined, 'GET')
const si = solr.status.chunks.index
const es = await json(`${ES}/chunks/_stats/store,docs`, undefined, 'GET')
console.log(`Solr ${si.numDocs} 本 ${si.size}`)
console.log(`ES ${es._all.primaries.docs.count} 本 ${(es._all.primaries.store.size_in_bytes / 1024 / 1024).toFixed(2)}MB`)
