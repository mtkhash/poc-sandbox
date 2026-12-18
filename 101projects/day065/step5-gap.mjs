// 入れ直しの間に「どれも見えない」「古いのと新しいのが両方見える」瞬間がどれだけ出るか、A・B を繰り返して数える（day65 ステップ5）
// step5.mjs の 3 の後に動かす（out/docs-exp に変えたリモートワーク規程がある）
// SLOW=ms で、埋め込みに時間がかかる文書（長い文書・遅い埋め込み API）のつもりで、埋め込みの後に待ちを足す
import { spawn } from 'node:child_process'
import { join } from 'node:path'
import { embedder } from '../day051/lib.mjs'
import { DIR } from './docs.mjs'
import { json, MAPPING } from './es.mjs'
import { localDocs, indexedDocs, plan, apply } from './sync.mjs'

const INDEX = 'docs_sync'
const N = Number(process.env.N ?? 20)
const SLOW = Number(process.env.SLOW ?? 0)
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms))
const e = await embedder()
const embed = async (t) => { const v = await e.embed(t); if (SLOW) await sleep(SLOW); return v }

async function sync(strategy, dir, mark) {
  process.env.DOCS_DIR = dir
  const local = await localDocs()
  const indexed = await indexedDocs(INDEX)
  await apply(INDEX, plan(local, indexed), local, indexed, embed, strategy, mark)
  return local
}

const rows = {}
for (const strategy of ['A', 'B']) {
  const r = { 回数: N, 'なし が出た': 0, '両方 が出た': 0, 'なし の最長': 0, '書いてから新しいのが見えるまで（中央）': [] }
  for (let i = 0; i < N; i++) {
    await json(`/${INDEX}`, undefined, 'DELETE').catch(() => {})
    await json(`/${INDEX}`, MAPPING, 'PUT')
    await sync(strategy, join(DIR, 'docs'))
    await json(`/${INDEX}/_refresh`)
    const oldHash = [...(await indexedDocs(INDEX)).get('remote-work').hashes][0]
    const poller = spawn('node', ['poll.mjs', INDEX, 'remote-work'], { cwd: DIR })
    let buf = ''
    poller.stdout.on('data', (d) => { buf += d })
    await sleep(300 + Math.random() * 1000) // refresh の周期とずらす
    let tEnd = 0
    const t0 = Date.now()
    const local = await sync(strategy, join(DIR, 'out/docs-exp'), (name) => { if (name === '終わり') tEnd = Date.now() })
    await sleep(1500)
    poller.kill()
    const newHash = local.get('remote-work').hash
    const samples = buf.trim().split('\n').map((l) => JSON.parse(l)).filter((x) => x.t >= t0)
    let noneStart = null, noneMax = 0, both = false, firstNew = null
    for (const s of samples) {
      const o = s.hashes[oldHash] ?? 0, n = s.hashes[newHash] ?? 0
      if (!o && !n) { noneStart ??= s.t; noneMax = Math.max(noneMax, s.t - noneStart) } else noneStart = null
      if (o && n) both = true
      if (n && firstNew === null) firstNew = s.t
    }
    if (noneMax > 0 || samples.some((s) => !Object.keys(s.hashes).length)) r['なし が出た']++
    if (both) r['両方 が出た']++
    r['なし の最長'] = Math.max(r['なし の最長'], noneMax)
    r['書いてから新しいのが見えるまで（中央）'].push(firstNew - tEnd)
  }
  const v = r['書いてから新しいのが見えるまで（中央）'].sort((a, b) => a - b)
  r['書いてから新しいのが見えるまで（中央）'] = `${v[v.length >> 1]}ms（${v[0]}〜${v.at(-1)}）`
  r['なし の最長'] = `${r['なし の最長']}ms`
  rows[strategy] = r
}
console.log(`埋め込みの後の待ち: ${SLOW}ms`)
console.table(rows)
