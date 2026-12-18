// チャンクを埋め込んで chunks テーブルに入れる
// TABLE=名前 で別のテーブルに、MAX=文字数・DEPTH=2 で区切り方を変える
import pgvector from 'pgvector'
import { connect, embedder } from './lib.mjs'
import { loadChunks, passageOf } from './chunk.mjs'

const table = process.env.TABLE ?? 'chunks'
const maxChars = Number(process.env.MAX ?? 500)
const depth = Number(process.env.DEPTH ?? 3)
const toText = process.env.NO_HEADING ? (c) => c.body : passageOf

const db = await connect()
await db.query('CREATE EXTENSION IF NOT EXISTS vector')
await db.query(`DROP TABLE IF EXISTS ${table}`)
await db.query(`CREATE TABLE ${table} (
  id serial PRIMARY KEY, source text NOT NULL, day text NOT NULL, version text,
  title text NOT NULL, heading text NOT NULL, body text NOT NULL, tokens int NOT NULL,
  embedding vector(384) NOT NULL)`)

const t0 = performance.now()
const { embed, tokens } = await embedder()
console.log(`model ready ${((performance.now() - t0) / 1000).toFixed(1)}s`)

const chunks = loadChunks({ maxChars, depth })
const t1 = performance.now()
for (const c of chunks) {
  const text = `passage: ${toText(c)}`
  const [v] = await embed([text])
  await db.query(
    `INSERT INTO ${table} (source, day, version, title, heading, body, tokens, embedding) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
    [c.source, c.day, c.version, c.title, c.heading, c.body, tokens(text), pgvector.toSql(v)])
}
const sec = (performance.now() - t1) / 1000
console.log(`${chunks.length} chunks ${sec.toFixed(1)}s (${((sec / chunks.length) * 1000).toFixed(1)}ms/chunk)`)
await db.end()
