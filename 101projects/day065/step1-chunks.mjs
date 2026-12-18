// チャンクの数とトークン数（e5 の数え方）を、md と pdf で比べる（day65 ステップ1）
import { embedder } from '../day051/lib.mjs'
import { loadChunks, passageOf } from './chunk.mjs'

const chunks = await loadChunks()
const { tokens } = await embedder()
const rows = {}
for (const c of chunks) {
  const r = (rows[c.format] ??= { 文書: new Set(), チャンク: 0, tok: [] })
  r.文書.add(c.doc_id); r.チャンク++; r.tok.push(tokens(`passage: ${passageOf(c)}`))
}
console.table(Object.fromEntries(Object.entries(rows).map(([k, r]) => {
  const t = r.tok.sort((a, b) => a - b)
  return [k, { 文書: r.文書.size, チャンク: r.チャンク, '1本あたり': (r.チャンク / r.文書.size).toFixed(1), 'トークン 中央': t[t.length >> 1], 'トークン 最大': t.at(-1), '512超': t.filter((x) => x > 512).length }]
})))
const wr = chunks.filter((c) => c.doc_id === 'work-rules')
console.log(wr.map((c) => `--- work-rules #${c.no}\n${c.body.slice(0, 160)}`).join('\n'))
console.log(chunks.filter((c) => c.doc_id === 'travel').map((c) => `--- travel #${c.no}\n${c.body}`).join('\n'))
