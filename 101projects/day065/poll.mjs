// 更新の間、1つの文書のチャンクが検索からどう見えるかを 10ms ごとに記録する（day65 ステップ5）
// 別のプロセスで動かす（埋め込みは CPU を使うので、同じプロセスだと見に行く間隔がずれる）
// node poll.mjs 索引 文書ID → 1行ずつ {t, hashes: {ハッシュ: 数}} を出す
import { json } from './es.mjs'

const [index, docId] = process.argv.slice(2)
for (;;) {
  const r = await json(`/${index}/_search`, { size: 50, _source: ['hash', 'no'], query: { term: { doc_id: docId } } })
  const hashes = {}
  for (const h of r.hits.hits) hashes[h._source.hash] = (hashes[h._source.hash] ?? 0) + 1
  process.stdout.write(JSON.stringify({ t: Date.now(), hashes }) + '\n')
  await new Promise((ok) => setTimeout(ok, 10))
}
