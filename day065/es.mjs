// ES への問い合わせと、検索の3つの形（day65 ステップ2）
export const ES = 'http://localhost:9265'
// NOISE=1 で、day51 の README のチャンクを「開発部の Wiki」として混ぜた索引を使う
export const INDEX = process.env.INDEX ?? (process.env.NOISE ? 'docs_noise' : 'docs')

// 索引の定義。hash は差分の更新（ステップ5）で、入れた中身を見分けるのに使う
const text = { type: 'text', analyzer: 'kuromoji' }
export const MAPPING = {
  settings: { number_of_shards: 1, number_of_replicas: 0 },
  mappings: {
    properties: {
      doc_id: { type: 'keyword' }, groups: { type: 'keyword' }, format: { type: 'keyword' }, no: { type: 'integer' }, hash: { type: 'keyword' },
      title: text, heading: text, body: text,
      embedding: { type: 'dense_vector', dims: 384, similarity: 'cosine', index: true, index_options: { type: 'hnsw' } },
    },
  },
}

export async function json(path, body, method = 'POST') {
  const res = await fetch(`${ES}${path}`, {
    method,
    headers: { 'content-type': body && typeof body === 'string' ? 'application/x-ndjson' : 'application/json' },
    body: body === undefined ? undefined : typeof body === 'string' ? body : JSON.stringify(body),
  })
  const data = await res.json()
  if (!res.ok) { const e = new Error(`${res.status} ${path}: ${JSON.stringify(data.error?.root_cause?.[0] ?? data.error).slice(0, 300)}`); e.status = res.status; throw e }
  return data
}

const FIELDS = ['title', 'heading', 'body']
// HNSW で見て回る候補の数。100 では 2,000 本で上位10の再現率 81%、500 で 100%（step2-candidates.mjs）
export const NUM_CANDIDATES = Number(process.env.NC ?? 500)
export const bm25 = (q, size = 50, filter = []) => ({ query: { bool: { must: { multi_match: { query: q, fields: FIELDS } }, filter } }, size })
export const knn = (vec, size = 50, filter = []) => ({ knn: { field: 'embedding', query_vector: vec, k: size, num_candidates: NUM_CANDIDATES, filter }, size })
// ES の中で混ぜる（retriever.rrf）
export const rrf = (q, vec, size = 50, filter = []) => ({
  retriever: {
    rrf: {
      retrievers: [
        { standard: { query: { bool: { must: { multi_match: { query: q, fields: FIELDS } }, filter } } } },
        { knn: { field: 'embedding', query_vector: vec, k: size, num_candidates: NUM_CANDIDATES, filter } },
      ],
      rank_window_size: size,
      rank_constant: 60,
    },
  },
  size,
})

export const search = async (body) => {
  const t = performance.now()
  const r = await json(`/${INDEX}/_search`, { ...body, _source: { excludes: ['embedding'] } })
  return { hits: r.hits.hits, ms: performance.now() - t, took: r.took }
}

// アプリで混ぜる RRF（day52 と同じ）。2 つの結果の順位から 1/(60+順位) を足す
export function appRrf(lists, k = 60) {
  const score = new Map()
  const hit = new Map()
  for (const list of lists) list.forEach((h, i) => { score.set(h._id, (score.get(h._id) ?? 0) + 1 / (k + i + 1)); hit.set(h._id, h) })
  return [...score].sort((a, b) => b[1] - a[1]).map(([id, s]) => ({ ...hit.get(id), _score: s }))
}
