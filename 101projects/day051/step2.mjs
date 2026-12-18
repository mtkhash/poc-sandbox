// 質問を3つの検索にかけ、上位5件に正解が入るかを比べる
import { readFileSync } from 'node:fs'
import pgvector from 'pgvector'
import { connect, embedder } from './lib.mjs'

const table = process.env.TABLE ?? 'chunks'
const questions = JSON.parse(readFileSync(new URL('questions.json', import.meta.url)))
const db = await connect()
await db.query('CREATE EXTENSION IF NOT EXISTS pg_trgm')
const { embed } = await embedder()
const embedMs = []
const TEXT = `title || ' ' || heading || ' ' || body`
const COLS = 'id, source, day, version, heading, title'

export const searches = {
  // 含む語の数が多い順
  ilike: (q) => db.query(`SELECT ${COLS}, (${q.words.map((_, i) => `(${TEXT} ILIKE $${i + 1})::int`).join('+')}) AS n
    FROM ${table} WHERE ${q.words.map((_, i) => `${TEXT} ILIKE $${i + 1}`).join(' OR ')} ORDER BY n DESC, id LIMIT 5`, q.words.map((w) => `%${w}%`)),
  // 語の出てくる回数が多い順（ilike の同点を id でなく回数で並べる）
  ilikeN: (q) => db.query(`SELECT ${COLS} FROM ${table} WHERE ${q.words.map((_, i) => `${TEXT} ILIKE $${i + 1}`).join(' OR ')}
    ORDER BY (${q.words.map((_, i) => `(${TEXT} ILIKE $${i + 1})::int`).join('+')}) DESC,
      (${q.words.map((_, i) => `(length(lower(${TEXT})) - length(replace(lower(${TEXT}), lower(replace($${i + 1}, '%', '')), '')))`).join('+')}) DESC, id LIMIT 5`, q.words.map((w) => `%${w}%`)),
  trgm: (q) => db.query(`SELECT ${COLS} FROM ${table} ORDER BY word_similarity($1, ${TEXT}) DESC, id LIMIT 5`, [q.q]),
  vector: async (q) => {
    const t0 = performance.now()
    const [v] = await embed([`query: ${q.q}`])
    embedMs.push(performance.now() - t0)
    return db.query(`SELECT ${COLS} FROM ${table} ORDER BY embedding <=> $1 LIMIT 5`, [pgvector.toSql(v)])
  },
}

const hit = (q, r) => q.days
  ? q.days.includes(r.day)
  : r.source === q.source && (!q.version || r.version === q.version) && (!q.heading || new RegExp(q.heading).test(`${r.title} ${r.heading}`))

const results = {}
const inAll = async (q) => {
  const { rows } = await db.query(`SELECT ${COLS} FROM ${table} WHERE ${q.words.map((_, i) => `${TEXT} ILIKE $${i + 1}`).join(' OR ')}`, q.words.map((w) => `%${w}%`))
  return { matched: rows.length, ok: rows.filter((r) => hit(q, r)).length }
}
for (const [name, run] of Object.entries(searches)) {
  for (const q of questions) {
    const t0 = performance.now()
    const { rows } = await run(q)
    const ms = performance.now() - t0
    const rank = rows.findIndex((r) => hit(q, r)) + 1
    ;(results[q.kind] ??= {})[name] ??= []
    results[q.kind][name].push({ q: q.q, rank, n: rows.length, ms })
  }
}

for (const [kind, byName] of Object.entries(results)) {
  console.log(`\n## ${kind}`)
  for (const [name, rs] of Object.entries(byName)) {
    const recall = rs.filter((r) => r.rank).length / rs.length
    const mrr = rs.reduce((a, r) => a + (r.rank ? 1 / r.rank : 0), 0) / rs.length
    const ms = rs.reduce((a, r) => a + r.ms, 0) / rs.length
    console.log(`${name.padEnd(7)} recall@5 ${(recall * 100).toFixed(0)}%  MRR ${mrr.toFixed(2)}  ${ms.toFixed(1)}ms  0件 ${rs.filter((r) => !r.n).length}`)
  }
  for (const i in byName.ilike) {
    const q = questions.find((x) => x.q === byName.ilike[i].q)
    const a = await inAll(q)
    console.log(`  ${q.q.slice(0, 28).padEnd(30)} ${Object.values(byName).map((rs) => rs[i].rank || '-').join(' / ')}   語を含む ${a.matched}本・うち正解 ${a.ok}本`)
  }
}
console.log(`\n埋め込み ${(embedMs.reduce((a, b) => a + b, 0) / embedMs.length).toFixed(1)}ms/問（vector の時間に含む）`)
await db.end()
