// 意味で検索する: node search.mjs "質問"
import pgvector from 'pgvector'
import { connect, embedder } from './lib.mjs'

const table = process.env.TABLE ?? 'chunks'
const db = await connect()
const { embed } = await embedder()
for (const q of process.argv.slice(2)) {
  const [v] = await embed([`query: ${q}`])
  const { rows } = await db.query(
    `SELECT day, version, heading, round((embedding <=> $1)::numeric, 3) dist FROM ${table} ORDER BY embedding <=> $1 LIMIT 5`,
    [pgvector.toSql(v)])
  console.log(`\n${q}`)
  for (const r of rows) console.log(`  ${r.dist}  ${r.day}${r.version ? `/${r.version}` : ''}  ${r.heading.slice(0, 60)}`)
}
await db.end()
