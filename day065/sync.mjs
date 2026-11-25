// 差分の更新（day65 ステップ5）
// 文書ごとに「入れる中身」（題・グループ・見出し・本文）のハッシュを取り、ES に入っているハッシュと比べる。
// 新しい → 入れる / 変わった → 入れ直す / 消えた → 消す / 同じ → 何もしない（埋め込みもしない）
// グループもハッシュに入れるので、閲覧権限だけ変えた時も入れ直す
import { createHash } from 'node:crypto'
import { loadChunks, passageOf } from './chunk.mjs'
import { normalize } from './docs.mjs'
import { json } from './es.mjs'

export const hashOf = (chunks) =>
  createHash('sha256').update(JSON.stringify(chunks.map((c) => [c.title, c.groups, c.heading, c.body]))).digest('hex').slice(0, 12)

// 手元の文書をチャンクにして、文書ごとにまとめる
export async function localDocs() {
  const byDoc = new Map()
  for (const c of await loadChunks()) {
    const n = { ...c, title: normalize(c.title), heading: normalize(c.heading), body: normalize(c.body) }
    if (!byDoc.has(c.doc_id)) byDoc.set(c.doc_id, [])
    byDoc.get(c.doc_id).push(n)
  }
  return new Map([...byDoc].map(([id, chunks]) => [id, { hash: hashOf(chunks), chunks }]))
}

// ES に入っている文書ごとのハッシュと、チャンクの _id
export async function indexedDocs(index) {
  const r = await json(`/${index}/_search`, { size: 10000, _source: ['doc_id', 'hash'], query: { match_all: {} } })
  const m = new Map()
  for (const h of r.hits.hits) {
    const d = m.get(h._source.doc_id) ?? { hashes: new Set(), ids: [] }
    d.hashes.add(h._source.hash); d.ids.push(h._id)
    m.set(h._source.doc_id, d)
  }
  return m
}

export function plan(local, indexed) {
  const p = { add: [], change: [], remove: [], same: [] }
  for (const [id, d] of local) {
    const x = indexed.get(id)
    if (!x) p.add.push(id)
    else if (x.hashes.size !== 1 || !x.hashes.has(d.hash)) p.change.push(id)
    else p.same.push(id)
  }
  for (const id of indexed.keys()) if (!local.has(id)) p.remove.push(id)
  return p
}

// 入れ直し方（ステップ5で比べる）
//   A: 先に消す → 埋め込む → 入れる（_id は 文書#番号）
//   B: 先に埋め込む → 古い _id を消すのと新しい _id を入れるのを、1回の _bulk で（_id は 文書@ハッシュ#番号）
//   C: 埋め込む → 番号ごとに上書き（消さない。_id は 文書#番号）
export const idOf = (strategy, c, hash) => (strategy === 'B' ? `${c.doc_id}@${hash}#${c.no}` : `${c.doc_id}#${c.no}`)

const bulk = (index, lines) => json(`/${index}/_bulk`, lines.join('\n') + '\n')

export async function apply(index, p, local, indexed, embed, strategy = 'B', mark = () => {}) {
  const t = { embed: 0, es: 0 }
  const embedDoc = async (id) => {
    const s = performance.now()
    const { chunks } = local.get(id)
    const vecs = await embed(chunks.map((c) => `passage: ${passageOf(c)}`))
    t.embed += performance.now() - s
    return chunks.map((c, i) => ({ ...c, hash: local.get(id).hash, embedding: vecs[i] }))
  }
  const indexOps = (docs) => docs.flatMap((c) => [JSON.stringify({ index: { _id: idOf(strategy, c, c.hash) } }), JSON.stringify(c)])
  for (const id of [...p.add, ...p.change]) {
    const old = indexed.get(id)?.ids ?? []
    if (strategy === 'A') {
      mark('消す')
      let s = performance.now()
      if (old.length) await bulk(index, old.map((_id) => JSON.stringify({ delete: { _id } })))
      t.es += performance.now() - s
      mark('埋め込む')
      const docs = await embedDoc(id)
      mark('入れる')
      s = performance.now()
      await bulk(index, indexOps(docs))
      t.es += performance.now() - s
    } else {
      mark('埋め込む')
      const docs = await embedDoc(id)
      const keep = new Set(docs.map((c) => idOf(strategy, c, c.hash)))
      const dels = strategy === 'B' ? old.filter((_id) => !keep.has(_id)).map((_id) => JSON.stringify({ delete: { _id } })) : []
      mark(strategy === 'B' ? '消す＋入れる' : '上書き')
      const s = performance.now()
      await bulk(index, [...dels, ...indexOps(docs)])
      t.es += performance.now() - s
    }
  }
  if (p.remove.length) {
    mark('消えた文書を消す')
    const s = performance.now()
    await bulk(index, p.remove.flatMap((id) => indexed.get(id).ids.map((_id) => JSON.stringify({ delete: { _id } }))))
    t.es += performance.now() - s
  }
  mark('終わり')
  return t
}
