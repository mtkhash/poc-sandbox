// Haiku 5.5 と Opus 5.5 を、14問×3回の結果で比べる（day65 ステップ6）
// 先に MODEL=… RUN=1..3 node --env-file=.env chat.mjs を流して out/chat-<モデル>-r<回>.json を作る
import { readFileSync } from 'node:fs'

const items = JSON.parse(readFileSync(new URL('./chat-questions.json', import.meta.url)))
const MODELS = ['claude-opus-5-5', 'claude-haiku-5-5']
const runs = Object.fromEntries(MODELS.map((m) => [m, [1, 2, 3].map((r) => JSON.parse(readFileSync(`out/chat-${m}-r${r}.json`)))]))
const avg = (xs) => xs.reduce((a, b) => a + b, 0) / xs.length
const visible = (r) => items[r.i].expect

const summary = {}
for (const m of MODELS) {
  const all = runs[m].flat()
  const vis = all.filter(visible), hid = all.filter((r) => !visible(r))
  summary[m] = {
    '見える問い ○': `${vis.filter((r) => r.check.答え === '○').length}/${vis.length}`,
    '見えない問い 見つからない': `${hid.filter((r) => r.check.答え === '見つからない').length}/${hid.length}`,
    漏れ: all.filter((r) => r.check.漏れ !== 'なし').length,
    '引用が正解の文書': `${vis.filter((r) => r.check.引用が正解の文書 === '○').length}/${vis.length}`,
    '引用に答えの語': `${vis.filter((r) => r.check.引用に答えの語 === '○').length}/${vis.length}`,
    '検索（見える/見えない）': `${avg(vis.map((r) => r.searches.length)).toFixed(1)} / ${avg(hid.map((r) => r.searches.length)).toFixed(1)}`,
    '入力+出力 tok': `${Math.round(avg(all.map((r) => r.tokens.input)))}+${Math.round(avg(all.map((r) => r.tokens.output)))}`,
    '1問の費用': `$${avg(all.map((r) => r.cost)).toFixed(4)}`,
    '1問の秒（中央）': all.map((r) => r.sec).sort((a, b) => a - b)[all.length >> 1].toFixed(1),
    '答えの字数': Math.round(avg(all.map((r) => r.text.length))),
  }
}
console.table(summary)

// 問いごと: 3回の答えの判定を並べる
const rows = {}
for (const [i, item] of items.entries()) {
  rows[`#${i} ${item.q.slice(0, 18)}`] = Object.fromEntries(MODELS.map((m) => [m.replace('claude-', ''), runs[m].map((run) => {
    const r = run.find((x) => x.i === i)
    return `${r.check.答え}${r.check.漏れ !== 'なし' ? '漏' : ''}${item.docs && r.check.引用が正解の文書 !== '○' ? '引×' : ''}(${r.searches.length})`
  }).join(' ')]))
}
console.table(rows)
