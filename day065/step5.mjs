// 差分の更新を測る（day65 ステップ5）。索引 docs_sync を使い、ほかの索引には触らない
// 文書の書き換えは out/docs-exp（docs/ の写し）で行い、docs/ は変えない
import { readFileSync, writeFileSync, mkdirSync, rmSync, cpSync, readdirSync } from 'node:fs'
import { createHash } from 'node:crypto'
import { spawn, execFileSync } from 'node:child_process'
import { join } from 'node:path'
import { embedder } from '../day051/lib.mjs'
import { DIR } from './docs.mjs'
import { json, MAPPING } from './es.mjs'
import { localDocs, indexedDocs, plan, apply } from './sync.mjs'

const INDEX = 'docs_sync'
const EXP = join(DIR, 'out/docs-exp')
const { embed } = await embedder()
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms))
const ms = (x) => `${Math.round(x)}ms`

async function reset() {
  await json(`/${INDEX}`, undefined, 'DELETE').catch(() => {})
  await json(`/${INDEX}`, MAPPING, 'PUT')
}
async function sync(strategy, dir, mark) {
  process.env.DOCS_DIR = dir
  let s = performance.now()
  const local = await localDocs()
  const indexed = await indexedDocs(INDEX)
  const p = plan(local, indexed)
  const tPlan = performance.now() - s
  s = performance.now()
  const t = await apply(INDEX, p, local, indexed, embed, strategy, mark)
  return { p, tPlan, tApply: performance.now() - s, ...t }
}
const count = (p) => `新規 ${p.add.length}・変更 ${p.change.length}・削除 ${p.remove.length}・同じ ${p.same.length}`

// 1. PDF のバイトのハッシュと、抜いた文字のハッシュ（作り直す前と後）
{
  const pdfHash = () => Object.fromEntries(readdirSync(join(DIR, 'out/pdf')).map((f) => [f, createHash('sha256').update(readFileSync(join(DIR, 'out/pdf', f))).digest('hex')]))
  process.env.DOCS_DIR = join(DIR, 'docs')
  const before = pdfHash()
  const textBefore = await localDocs()
  execFileSync('node', ['render.mjs'], { cwd: DIR })
  const after = pdfHash()
  const textAfter = await localDocs()
  const pdfs = Object.keys(before)
  console.log('1. PDF を作り直した時、ハッシュが変わった数:',
    `バイト ${pdfs.filter((f) => before[f] !== after[f]).length}/${pdfs.length}`,
    `抜いた文字 ${pdfs.filter((f) => textBefore.get(f.replace('.pdf', '')).hash !== textAfter.get(f.replace('.pdf', '')).hash).length}/${pdfs.length}`)
}

// 2. 全部入れる（空から）と、変更がない時の同期
{
  await reset()
  const full = await sync('B', join(DIR, 'docs'))
  await json(`/${INDEX}/_refresh`)
  const none = await sync('B', join(DIR, 'docs'))
  console.log('2. 同期の時間')
  console.table({
    '空から全部': { 計画: count(full.p), '読む・比べる': ms(full.tPlan), 埋め込み: ms(full.embed), ES: ms(full.es), 合計: ms(full.tPlan + full.tApply) },
    '変更なし': { 計画: count(none.p), '読む・比べる': ms(none.tPlan), 埋め込み: ms(none.embed), ES: ms(none.es), 合計: ms(none.tPlan + none.tApply) },
  })
}

// 3. 1本を変えた時の、入れ直し方ごとの見え方
// リモートワーク規程: 手当を廃止し、手当と勤怠の節を消す（5 チャンク → 3 チャンク）
rmSync(EXP, { recursive: true, force: true })
cpSync(join(DIR, 'docs'), EXP, { recursive: true })
const rw = readFileSync(join(EXP, 'remote-work.md'), 'utf8')
writeFileSync(join(EXP, 'remote-work.md'), rw
  .replace('規程番号 HR-07。自宅などで働く時の決まり。', '規程番号 HR-07。自宅などで働く時の決まり。2026年12月1日から、リモートワークの手当は廃止した。勤怠の決まりは就業規則に移した。')
  .replace(/\n## 手当[\s\S]*$/, '\n'))

const rows = {}
for (const strategy of ['A', 'B', 'C']) {
  await reset()
  await sync(strategy, join(DIR, 'docs'))
  await json(`/${INDEX}/_refresh`)
  const oldHash = [...(await indexedDocs(INDEX)).get('remote-work').hashes][0]
  const poller = spawn('node', ['poll.mjs', INDEX, 'remote-work'], { cwd: DIR })
  let buf = ''
  poller.stdout.on('data', (d) => { buf += d })
  await sleep(500)
  const marks = []
  const t0 = Date.now()
  const r = await sync(strategy, EXP, (name) => marks.push([name, Date.now() - t0]))
  await sleep(2500)
  poller.kill()
  const newHash = (await localDocs()).get('remote-work').hash
  // 見え方を状態にして、続いた長さを並べる
  const samples = buf.trim().split('\n').map((l) => JSON.parse(l)).filter((x) => x.t >= t0)
  const stateOf = (h) => {
    const o = h[oldHash] ?? 0, n = h[newHash] ?? 0
    return o && n ? `古${o}＋新${n}` : o ? `古${o}` : n ? `新${n}` : 'なし'
  }
  const seq = []
  for (const s of samples) {
    const st = stateOf(s.hashes)
    if (seq.at(-1)?.st === st) seq.at(-1).end = s.t - t0
    else seq.push({ st, start: s.t - t0, end: s.t - t0 })
  }
  rows[strategy] = {
    '見え方（同期の開始からの ms）': seq.map((x) => `${x.st} ${x.start}–${x.end}`).join(' → '),
    '手順（ms）': marks.map(([n, t]) => `${n} ${t}`).join(' / '),
    '埋め込み': ms(r.embed),
  }
}
console.log('3. リモートワーク規程を 5 チャンク → 3 チャンクに変えた時（古=前のハッシュ、新=後のハッシュのチャンクの数）')
console.table(rows)
const left = await json(`/${INDEX}/_search`, { size: 10, _source: ['no', 'hash', 'heading'], query: { term: { doc_id: 'remote-work' } } })
console.log('   C のあとの remote-work:', left.hits.hits.map((h) => `${h._id}(${h._source.hash.slice(0, 4)}) ${h._source.heading}`).join(' / '))
const again = await sync('B', EXP)
console.log('   C のあとにハッシュで同期し直す:', count(again.p))

// 4. 文書を消す・閲覧権限だけ変える
// 社内報を消し、IT ヘルプデスクの FAQ を all → eng にする
rmSync(join(EXP, 'newsletter.md'))
const faq = readFileSync(join(EXP, 'helpdesk-faq.md'), 'utf8')
writeFileSync(join(EXP, 'helpdesk-faq.md'), faq.replace('groups: [all]', 'groups: [eng]'))
await json(`/${INDEX}/_refresh`)
const r4 = await sync('B', EXP)
await json(`/${INDEX}/_refresh`)
const seen = async (groups) => (await json(`/${INDEX}/_search`, { size: 50, _source: ['doc_id'], query: { bool: { filter: [{ terms: { groups } }, { terms: { doc_id: ['newsletter', 'helpdesk-faq'] } }] } } })).hits.hits.map((h) => h._source.doc_id)
console.log('4. 消す・権限を変える:', count(r4.p), `埋め込み ${ms(r4.embed)}`,
  '/ 一般に見える:', [...new Set(await seen(['all']))], '/ 開発に見える:', [...new Set(await seen(['all', 'eng']))])
