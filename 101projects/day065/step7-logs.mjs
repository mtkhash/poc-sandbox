// 問いのログから検索の正解を作り、人が付けた正解と比べる（day65 ステップ7）
// NOISE=1 node --env-file=.env step7-logs.mjs。ステップ2の 27 問を Haiku のチャットに流し（全部見える人・2,000 本の索引）、
// 答えが引用した文書を「ログの正解」にして、BM25・kNN・RRF の hit@1 を、人の正解（questions.json）と並べる
import { readFileSync, writeFileSync } from 'node:fs'
import { embedder } from '../day051/lib.mjs'
import { normalize } from './docs.mjs'
import { bm25, knn, rrf, search } from './es.mjs'

process.env.MODEL ??= 'claude-haiku-5-5'
const { ask } = await import('./chat.mjs')
const questions = JSON.parse(readFileSync(new URL('./questions.json', import.meta.url)))
const { embed } = await embedder()
const docOf = (s) => s.replace(/^doc:\/\//, '').replace(/#\d+$/, '')

// 1. ログを作る（4 問ずつ並べる）。REUSE=1 で前に作った out/step7-logs.json を使う
const logs = process.env.REUSE ? JSON.parse(readFileSync('out/step7-logs.json')) : []
if (!logs.length) for (let i = 0; i < questions.length; i += 4) {
  logs.push(...await Promise.all(questions.slice(i, i + 4).map(async (item) => {
    const r = await ask('全部', item.q)
    return { ...item, cited: [...new Set(r.cites.map((c) => docOf(c.source)))], found: !/見つかりませんでした/.test(r.text), cost: r.cost, text: r.text }
  })))
}
if (!process.env.REUSE) writeFileSync('out/step7-logs.json', JSON.stringify(logs, null, 2))

// 2. 3 つの方法の 1 位の文書が、人の正解・ログの正解に入るか
const methods = { BM25: (q) => bm25(q), kNN: (q, v) => knn(v), RRF: (q, v) => rrf(q, v) }
const hit = Object.fromEntries(Object.keys(methods).map((k) => [k, { 人: 0, ログ: 0, 引用あり: 0 }]))
const diff = []
for (const x of logs) {
  const q = normalize(x.q)
  const v = (await embed([`query: ${q}`]))[0]
  for (const [name, fn] of Object.entries(methods)) {
    const top = (await search(fn(q, v))).hits[0]._source.doc_id
    if (x.docs.includes(top)) hit[name].人++
    if (x.cited.includes(top)) hit[name].ログ++
    if (x.cited.length && x.docs.includes(top)) hit[name].引用あり++
  }
  const same = x.cited.length && x.cited.every((d) => x.docs.includes(d)) && x.docs.some((d) => x.cited.includes(d))
  if (!same) diff.push({ 問い: x.q, 人の正解: x.docs.join(','), 引用した文書: x.cited.join(',') || '（なし）', 見つけた: x.found })
}
const n = logs.length
const nc = logs.filter((x) => x.cited.length).length
console.table(Object.fromEntries(Object.entries(hit).map(([k, h]) => [k, { '人の正解で hit@1': `${Math.round(100 * h.人 / n)}%`, 'ログの正解で hit@1': `${Math.round(100 * h.ログ / n)}%`, [`引用あり ${nc} 問: 人 / ログ`]: `${Math.round(100 * h.引用あり / nc)}% / ${Math.round(100 * h.ログ / nc)}%` }])))
console.log(`ログの正解が人の正解と同じ: ${n - diff.length}/${n}  見つからないと答えた: ${logs.filter((x) => !x.found).length}  費用 $${logs.reduce((a, x) => a + x.cost, 0).toFixed(3)}`)
console.table(diff)
