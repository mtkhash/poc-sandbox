// チャンクを埋め込み、ES に入れる（day65 ステップ2）
// 本文と題は normalize（NFKC ＋ 部首補助の表）をかけてから入れる。問いにも同じものをかける
import { embedder } from '../day051/lib.mjs'
import { loadChunks, passageOf } from './chunk.mjs'
import { normalize } from './docs.mjs'
import { json, INDEX } from './es.mjs'
import { loadChunks as wikiChunks } from '../day051/chunk.mjs'

const text = { type: 'text', analyzer: 'kuromoji' }
await json(`/${INDEX}`, undefined, 'DELETE').catch(() => {})
await json(`/${INDEX}`, {
  settings: { number_of_shards: 1, number_of_replicas: 0 },
  mappings: {
    properties: {
      doc_id: { type: 'keyword' }, groups: { type: 'keyword' }, format: { type: 'keyword' }, no: { type: 'integer' },
      title: text, heading: text, body: text,
      embedding: { type: 'dense_vector', dims: 384, similarity: 'cosine', index: true, index_options: { type: 'hnsw' } },
    },
  },
}, 'PUT')

// NOISE=1: day51 の README と day33 のドキュメントを（この day の README は今回の文書の説明を含むので除く）、eng だけが見る開発部の Wiki として足す
const wiki = process.env.NOISE
  ? wikiChunks().filter((c) => c.day !== 'day65').map((c, i) => ({ doc_id: `wiki:${c.day}${c.version ? `-${c.version}` : ''}`, title: c.title, heading: c.heading, body: c.body, groups: ['eng'], format: 'wiki', no: i }))
  : []
const chunks = [...(await loadChunks()), ...wiki].map((c) => ({ ...c, title: normalize(c.title), heading: normalize(c.heading), body: normalize(c.body) }))
const { embed } = await embedder()
const vecs = []
for (let i = 0; i < chunks.length; i += 32) vecs.push(...(await embed(chunks.slice(i, i + 32).map((c) => `passage: ${passageOf(c)}`))))
const nd = chunks.flatMap((c, i) => [
  JSON.stringify({ index: { _id: `${c.doc_id}#${c.no}` } }),
  JSON.stringify({ ...c, embedding: vecs[i] }),
]).join('\n') + '\n'
const r = await json(`/${INDEX}/_bulk?refresh=true`, nd)
console.log('入れた:', r.items.length, '誤り:', r.errors)
console.log(await json(`/${INDEX}/_count`, undefined, 'GET'))
