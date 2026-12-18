// 区切り方の比較と、意味＋文字列のハイブリッド（RRF）。同じ問いと同じ 50 語で測る
import { readFileSync } from 'node:fs'
import pgvector from 'pgvector'
import { connect, embedder } from './lib.mjs'

const questions = JSON.parse(readFileSync(new URL('questions.json', import.meta.url)))
const db = await connect()
const { embed } = await embedder()
const TEXT = `title || ' ' || heading || ' ' || body`
const COLS = 'id, source, day, version, title, heading, body'
const K = 60
const vec = async (q) => pgvector.toSql((await embed([`query: ${q}`]))[0])
const byVector = (t, v, n) => db.query(`SELECT ${COLS} FROM ${t} ORDER BY embedding <=> $1 LIMIT ${n}`, [v]).then((r) => r.rows)
const byTrgm = (t, q, n) => db.query(`SELECT ${COLS} FROM ${t} ORDER BY word_similarity($1, ${TEXT}) DESC, id LIMIT ${n}`, [q]).then((r) => r.rows)

const byTrgmStrict = (t, q, n) => db.query(`SELECT ${COLS} FROM ${t} WHERE word_similarity($1, ${TEXT}) >= 0.6 ORDER BY word_similarity($1, ${TEXT}) DESC, id LIMIT ${n}`, [q]).then((r) => r.rows)

// 2つの順位の表を、順位だけで1つにする
const rrf = (lists, limit = 5) => {
  const score = new Map()
  for (const rows of lists) {
    rows.forEach((r, i) => {
      const s = score.get(r.id) ?? { r, score: 0 }
      s.score += 1 / (K + i + 1)
      score.set(r.id, s)
    })
  }
  return [...score.values()].sort((a, b) => b.score - a.score).slice(0, limit).map((s) => s.r)
}

const hit = (q, r) => q.days
  ? q.days.includes(r.day)
  : r.source === q.source && (!q.version || r.version === q.version) && (!q.heading || new RegExp(q.heading).test(`${r.title} ${r.heading}`))

// step2-rare.mjs と同じ選び方の 50 語
const { rows: base } = await db.query('SELECT id, title, heading, body FROM chunks')
const where = new Map()
for (const c of base) {
  for (const w of new Set(c.body.match(/[A-Za-z_][A-Za-z0-9_.-]{5,}[A-Za-z0-9]/g) ?? [])) (where.get(w) ?? where.set(w, []).get(w)).push(c)
}
let seed = 51
const rnd = () => (seed = (seed * 1664525 + 1013904223) % 2 ** 32) / 2 ** 32
const rare = [...where].filter(([w, cs]) => cs.length === 1 && !`${cs[0].title} ${cs[0].heading}`.includes(w))
  .map((x) => [rnd(), x[0]]).sort((a, b) => a[0] - b[0]).slice(0, 50).map((x) => x[1])

const run = async (name, top5) => {
  const kinds = {}
  const seen = new Map()
  let rr = 0
  for (const q of questions) {
    const rows = await top5(q.q)
    const rank = rows.findIndex((r) => hit(q, r)) + 1
    ;(kinds[q.kind] ??= []).push(rank)
    if (q.kind === '言い換え') rr += rank ? 1 / rank : 0
    for (const r of rows) seen.set(r.id, { n: (seen.get(r.id)?.n ?? 0) + 1, r })
  }
  let rareHit = 0
  for (const w of rare) if ((await top5(w)).some((r) => r.body.includes(w))) rareHit++
  const pct = (a) => `${Math.round(a.filter(Boolean).length / a.length * 100)}%`
  console.log(`${name.padEnd(16)} 言い換え ${pct(kinds['言い換え'])}（MRR ${(rr / 10).toFixed(2)}）  固有名詞 ${pct(kinds['固有名詞'])}  day33 ${pct(kinds.day33)}  稀な語 ${rareHit}/50`)
  return { kinds, seen }
}

const tables = { 'A 基準': 'chunks', 'B 見出しなし': 'chunks_nohead', 'C 節ごと': 'chunks_section', 'D 250字': 'chunks_250' }
let a
for (const [name, t] of Object.entries(tables)) {
  const { rows: [{ n }] } = await db.query(`SELECT count(*)::int n FROM ${t}`)
  const r = await run(`${name}(${n})`, async (q) => byVector(t, await vec(q), 5))
  a ??= r
}
const hy = await run('E RRF(A+trgm)', async (q) => rrf([await byVector('chunks', await vec(q), 50), await byTrgm('chunks', q, 50)]))
const strict = await run('F RRF(しきい値)', async (q) => rrf([await byVector('chunks', await vec(q), 50), await byTrgmStrict('chunks', q, 50)]))
console.log('F の各問の順位', Object.values(strict.kinds).flat().join(' '))
console.log('E の各問の順位', Object.values(hy.kinds).flat().join(' '))
console.log('A の各問の順位', Object.values(a.kinds).flat().join(' '))

// 話題が混ざったチャンクは、何にでも近いか
const mixed = (r) => /確かめたいこと|まとめ/.test(r.heading)
const { rows: [{ total, mx }] } = await db.query(`SELECT count(*)::int total, count(*) FILTER (WHERE heading ~ '確かめたいこと|まとめ')::int mx FROM chunks`)
const entries = [...a.seen.values()]
const slots = entries.reduce((s, e) => s + e.n, 0)
const mixedSlots = entries.filter((e) => mixed(e.r)).reduce((s, e) => s + e.n, 0)
console.log(`全体の ${mx}/${total} (${(mx / total * 100).toFixed(1)}%) に対し、上位5件の ${mixedSlots}/${slots} (${(mixedSlots / slots * 100).toFixed(1)}%)`)
console.log(entries.sort((x, y) => y.n - x.n).slice(0, 6).map((e) => `${e.n}回 ${e.r.day} ${e.r.heading.slice(0, 30)}`).join('\n'))

// 説明用: 実際の問いでの RRF の計算
for (const q of ['指紋や顔でログインしたい', 'rows_affected']) {
  const v = await byVector('chunks', await vec(q), 50)
  const t = await (process.env.STRICT ? byTrgmStrict : byTrgm)('chunks', q, 50)
  console.log(`\n${q}（文字列の候補 ${t.length} 本）`)
  for (const r of rrf([v, t], 3)) {
    const a = v.findIndex((x) => x.id === r.id) + 1
    const b = t.findIndex((x) => x.id === r.id) + 1
    const s = (a ? 1 / (K + a) : 0) + (b ? 1 / (K + b) : 0)
    console.log(`  ${s.toFixed(5)}  意味 ${a || '-'}位 文字列 ${b || '-'}位  ${r.day} ${r.heading.slice(0, 28)}`)
  }
}
await db.end()
