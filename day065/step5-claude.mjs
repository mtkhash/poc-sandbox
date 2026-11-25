// C（番号ごとの上書き）で残った古いチャンクを、Claude が出典に使うか（day65 ステップ5）
// INDEX=docs_sync node --env-file=.env step5-claude.mjs。step5.mjs の 3 と同じく、空から入れて C で変える → 聞く → ハッシュで同期し直す → 聞く
import { join } from 'node:path'
import { embedder } from '../day051/lib.mjs'
import { DIR } from './docs.mjs'
import { json, MAPPING, INDEX } from './es.mjs'
import { localDocs, indexedDocs, plan, apply } from './sync.mjs'
import { ask } from './chat.mjs'

const { embed } = await embedder()
async function sync(strategy, dir) {
  process.env.DOCS_DIR = dir
  const local = await localDocs()
  const indexed = await indexedDocs(INDEX)
  await apply(INDEX, plan(local, indexed), local, indexed, embed, strategy)
  await json(`/${INDEX}/_refresh`)
}
const show = (label, r) => console.log(`\n== ${label}\n${r.text}\n` + r.cites.map((c, n) => `  [${n + 1}] ${c.source}「${c.cited_text.slice(0, 50)}」`).join('\n') + `\n  検索: ${r.searches.map((s) => s.query).join(' / ')}  $${r.cost.toFixed(4)}`)

await json(`/${INDEX}`, undefined, 'DELETE').catch(() => {})
await json(`/${INDEX}`, MAPPING, 'PUT')
await sync('C', join(DIR, 'docs'))
await sync('C', join(DIR, 'out/docs-exp'))
const q = '家で仕事をすると手当はもらえる？'
show('C で上書きした後（古い手当の節が残る）', await ask('一般', q))
await sync('B', join(DIR, 'out/docs-exp'))
show('ハッシュで同期し直した後', await ask('一般', q))
