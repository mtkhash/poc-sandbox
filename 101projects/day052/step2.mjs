// day51 と同じ 19 問と 50 語で、Solr と Elasticsearch の BM25、意味、意味＋BM25 の RRF を比べる
import { readFileSync } from 'node:fs'
import { SOLR, ES, chunks, json } from './lib.mjs'
import { embedder } from '../day051/lib.mjs'
import { passageOf } from '../day051/chunk.mjs'

const questions = JSON.parse(readFileSync(new URL('../day051/questions.json', import.meta.url)))
const docs = chunks()
const byId = new Map(docs.map((d) => [d.id, d]))

const solr = async (q, n) => {
  const u = new URLSearchParams({ q: q.replace(/[+\-!(){}[\]^"~*?:\\/&|]/g, ' '), defType: 'edismax', qf: 'title heading body', rows: n, fl: 'id' })
  return (await json(`${SOLR}/select?${u}`, undefined, 'GET')).response.docs.map((d) => byId.get(d.id))
}
const es = async (q, n) => (await json(`${ES}/chunks/_search`, {
  size: n, _source: false, query: { multi_match: { query: q, fields: ['title', 'heading', 'body'] } },
})).hits.hits.map((h) => byId.get(h._id))

// ベクトルは day51 と同じ。DB を使わず手元で計算する
const { embed } = await embedder()
const t0 = performance.now()
for (const d of docs) d.vec = (await embed([`passage: ${passageOf(d)}`]))[0]
console.log(`埋め込み ${((performance.now() - t0) / 1000).toFixed(1)}s`)
const dot = (a, b) => a.reduce((s, x, i) => s + x * b[i], 0)
const vector = async (q, n) => {
  const [v] = await embed([`query: ${q}`])
  return docs.map((d) => [dot(d.vec, v), d]).sort((a, b) => b[0] - a[0]).slice(0, n).map((x) => x[1])
}
const rrf = (lists, n = 5) => {
  const score = new Map()
  for (const rows of lists) rows.forEach((r, i) => score.set(r.id, { r, s: (score.get(r.id)?.s ?? 0) + 1 / (60 + i + 1) }))
  return [...score.values()].sort((a, b) => b.s - a.s).slice(0, n).map((x) => x.r)
}
const hybrid = async (q, n) => rrf([await vector(q, 50), await es(q, 50)], n)

const hit = (q, r) => q.days
  ? q.days.includes(r.day)
  : r.source === q.source && (!q.version || r.version === q.version) && (!q.heading || new RegExp(q.heading).test(`${r.title} ${r.heading}`))

// step2-rare.mjs（day51）と同じ選び方の 50 語
const where = new Map()
for (const c of docs) for (const w of new Set(c.body.match(/[A-Za-z_][A-Za-z0-9_.-]{5,}[A-Za-z0-9]/g) ?? [])) (where.get(w) ?? where.set(w, []).get(w)).push(c)
let seed = 51
const rnd = () => (seed = (seed * 1664525 + 1013904223) % 2 ** 32) / 2 ** 32
const rare = [...where].filter(([w, cs]) => cs.length === 1 && !`${cs[0].title} ${cs[0].heading}`.includes(w))
  .map((x) => [rnd(), x[0]]).sort((a, b) => a[0] - b[0]).slice(0, 50).map((x) => x[1])

const top = {}
for (const [name, run] of Object.entries({ Solr: solr, ES: es, 意味: vector, 'RRF(意味+BM25)': hybrid })) {
  const kinds = {}
  const ms = []
  top[name] = []
  for (const q of questions) {
    const t = performance.now()
    const rows = await run(q.q, 5)
    ms.push(performance.now() - t)
    top[name].push(rows.map((r) => r.id).join())
    ;(kinds[q.kind] ??= []).push(rows.findIndex((r) => hit(q, r)) + 1)
  }
  let rareHit = 0
  const missed = []
  for (const w of rare) {
    const rows = await run(w, 5)
    top[name].push(rows.map((r) => r.id).join())
    if (rows.some((r) => r.body.includes(w))) rareHit++
    else missed.push(w)
  }
  const pct = (a) => `${Math.round(a.filter(Boolean).length / a.length * 100)}%`
  const mrr = (a) => (a.reduce((s, r) => s + (r ? 1 / r : 0), 0) / a.length).toFixed(2)
  ms.sort((a, b) => a - b)
  console.log(`${name.padEnd(14)} 言い換え ${pct(kinds['言い換え'])}（MRR ${mrr(kinds['言い換え'])}）固有名詞 ${pct(kinds['固有名詞'])} day33 ${pct(kinds.day33)}（MRR ${mrr(kinds.day33)}）稀な語 ${rareHit}/50  p50 ${ms[ms.length >> 1].toFixed(1)}ms`)
  console.log(`  順位 ${Object.values(kinds).flat().join(' ')}`)
  if (missed.length) console.log(`  外した語 ${missed.slice(0, 10).join(' ')}`)
}
const same = top.Solr.filter((x, i) => x === top.ES[i]).length
const sameSet = top.Solr.filter((x, i) => [...x.split(',')].sort().join() === [...top.ES[i].split(',')].sort().join()).length
console.log(`Solr と ES: 上位5件が順番まで同じ ${same}/${top.Solr.length}、顔ぶれが同じ ${sameSet}/${top.Solr.length}`)
