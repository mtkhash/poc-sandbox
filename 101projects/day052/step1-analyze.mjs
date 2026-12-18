// 同じ文を Solr の text_ja と Elasticsearch の kuromoji に切らせて比べる
import { SOLR, ES, json } from './lib.mjs'

for (const text of ['パスワードのリセット', '荒らしの判定', 'rows_affected', 'post.remove', 'Retry-After', 'パスキーでログインした', '東京都に行く', '関西国際空港', '走った', 'タイムラインを取得したい']) {
  const es = await json(`${ES}/_analyze`, { analyzer: 'kuromoji', text })
  const u = new URLSearchParams({ 'analysis.fieldtype': 'text_ja', 'analysis.fieldvalue': text, wt: 'json' })
  const s = await json(`${SOLR}/analysis/field?${u}`, undefined, 'GET')
  const steps = s.analysis.field_types.text_ja.index
  const last = steps[steps.length - 1]
  console.log(`${text}\n  Solr: ${last.map((t) => t.text).join(' / ')}\n  ES  : ${es.tokens.map((t) => t.token).join(' / ')}`)
}
