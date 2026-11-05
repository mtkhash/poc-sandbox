// 質問から全チャンクへの距離の分布と、目当ての節の順位
import pgvector from 'pgvector'
import { connect, embedder } from './lib.mjs'

const db = await connect()
const { embed } = await embedder()
for (const [q, like] of [['パスワードを忘れた時はどうする？', 'ステップ4: パスワードのリセット'], ['タイムラインを取得したい', 'getTimeline%']]) {
  const [v] = await embed([`query: ${q}`])
  const { rows: [s] } = await db.query(`SELECT round(min(d)::numeric,3) min, round((percentile_cont(0.5) WITHIN GROUP (ORDER BY d))::numeric,3) med, round(max(d)::numeric,3) max
    FROM (SELECT embedding <=> $1 d FROM chunks) s`, [pgvector.toSql(v)])
  const { rows: r } = await db.query(`SELECT * FROM (SELECT day, heading, rank() OVER (ORDER BY embedding <=> $1)::int r, round((embedding <=> $1)::numeric,3) d FROM chunks) s WHERE heading LIKE $2 ORDER BY r LIMIT 3`, [pgvector.toSql(v), like])
  console.log(q, s, r.map((x) => `${x.r}位 ${x.d}`))
}
await db.end()
