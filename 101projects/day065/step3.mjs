// 閲覧権限で絞る（day65 ステップ3）。NOISE=1（Wiki 入りの 2,000 本）で動かす
// 人ごとのグループはログインの情報から決まる想定。問いの文からは決めない
import { readFileSync } from 'node:fs'
import { embedder } from '../day051/lib.mjs'
import { normalize } from './docs.mjs'
import { bm25, knn, rrf, search, json, INDEX, NUM_CANDIDATES } from './es.mjs'

export const USERS = { 一般: ['all'], 開発: ['all', 'eng'], 人事: ['all', 'hr'], 役員: ['all', 'exec'], 営業: ['all', 'sales'] }
const filterOf = (groups) => [{ terms: { groups } }]
const sees = (groups, hit) => hit._source.groups.some((g) => groups.includes(g))

const questions = JSON.parse(readFileSync(new URL('./questions.json', import.meta.url)))
const { embed } = await embedder()
const vecs = await embed(questions.map((q) => `query: ${normalize(q.q)}`))
// 正解の文書のグループ（見える問いかどうかを決める）
const docGroups = new Map()
for (const h of (await json(`/${INDEX}/_search`, { size: 200, query: { bool: { must_not: { term: { format: 'wiki' } } } }, _source: ['doc_id', 'groups'] })).hits.hits) docGroups.set(h._source.doc_id, h._source.groups)
const visibleQ = (groups, item) => item.docs.some((d) => docGroups.get(d).some((g) => groups.includes(g)))

// 1. 漏れ: 上位5チャンクに見えないものが入った (問い, 人) の数
const forms = {
  'filter なし': (q, v, f) => rrf(q, v, 50, []),
  'kNN だけ付け忘れ': (q, v, f) => {
    const b = rrf(q, v, 50, f); b.retriever.rrf.retrievers[1].knn.filter = []; return b
  },
  'BM25 だけ付け忘れ': (q, v, f) => {
    const b = rrf(q, v, 50, f); b.retriever.rrf.retrievers[0].standard.query.bool.filter = []; return b
  },
  'filter あり（両方）': (q, v, f) => rrf(q, v, 50, f),
}
const leak = {}
const ms = {}
for (const [name, form] of Object.entries(forms)) {
  let pairs = 0, bad = 0, chunks = 0
  ms[name] = []
  for (const [i, item] of questions.entries()) {
    for (const groups of Object.values(USERS)) {
      const r = await search(form(normalize(item.q), vecs[i], filterOf(groups)))
      ms[name].push(r.took)
      const n = r.hits.slice(0, 5).filter((h) => !sees(groups, h)).length
      pairs++; chunks += n; if (n) bad++
    }
  }
  leak[name] = { '漏れた（問い×人）': `${bad}/${pairs}`, '漏れたチャンク（上位5件のうち）': chunks, 'ES の took（中央 ms）': ms[name].sort((a, b) => a - b)[ms[name].length >> 1] }
}
console.log('1. 漏れ（RRF、上位5チャンク）'); console.table(leak)

// 2. kNN を後で捨てる vs 探しながら絞る: k=10 のうち、その人に残るチャンクの数
const post = {}
for (const [user, groups] of Object.entries(USERS)) {
  let left = 0, zero = 0, pre = 0
  for (const v of vecs) {
    const a = await search(knn(v, 10))
    const n = a.hits.filter((h) => sees(groups, h)).length
    left += n; if (n === 0) zero++
    pre += (await search(knn(v, 10, filterOf(groups)))).hits.length
  }
  post[user] = { 'グループ': groups.join(','), '後で捨てる: 残る平均': (left / vecs.length).toFixed(1), '後で捨てる: 0件の問い': `${zero}/${vecs.length}`, '探しながら絞る: 平均': (pre / vecs.length).toFixed(1) }
}
console.log('2. kNN の上位10件のうち、その人に残る数'); console.table(post)

// 3. 見える問いの hit@1（filter あり）と、見えない問いの1位
const docsOf = (hits) => [...new Set(hits.map((h) => h._source.doc_id))]
const acc = {}
const hidden = []
for (const [user, groups] of Object.entries(USERS)) {
  let n = 0, hit1 = 0
  for (const [i, item] of questions.entries()) {
    const docs = docsOf((await search(rrf(normalize(item.q), vecs[i], 50, filterOf(groups)))).hits)
    if (visibleQ(groups, item)) { n++; if (item.docs.includes(docs[0])) hit1++; else console.log('   外した:', user, item.q, '→', docs[0]) }
    else if (user === '一般') hidden.push({ 問い: item.q, 正解: item.docs.join(','), '一般の人の1位': docs[0], '2位': docs[1] })
  }
  acc[user] = { 見える問い: n, hit1: `${hit1}/${n}` }
}
console.log('3. 見える問いの hit@1（filter あり）'); console.table(acc)
console.log('   一般の人から見えない問いの1位'); console.table(hidden)

// 4. IDF: 一般の人が「手当」を検索した時、BM25 の n（その語を含むチャンクの数）に、見えないチャンク（eng・hr）が数えられるか
const q4 = { query: { bool: { must: { match: { body: '手当' } }, filter: filterOf(USERS.一般) } }, explain: true, size: 20, _source: ['doc_id'] }
const r4 = await json(`/${INDEX}/_search`, q4)
const findN = (e) => e.description.startsWith('n, number of documents') ? e.value : (e.details ?? []).map(findN).find((x) => x !== undefined)
const all = await json(`/${INDEX}/_search`, { query: { match: { body: '手当' } }, size: 50, _source: ['doc_id', 'groups'] })
const byGroup = {}
for (const h of all.hits.hits) byGroup[h._source.groups] = (byGroup[h._source.groups] ?? 0) + 1
console.log('4. 一般の「手当」: 見える結果', r4.hits.total.value, '件 / IDF の n:', findN(r4.hits.hits[0]._explanation), '/ 全体で「手当」を含むチャンクのグループ:', byGroup)
console.log('num_candidates:', NUM_CANDIDATES)
