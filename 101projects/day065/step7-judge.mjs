// ステップ6の 84 本の答えを、モデルに採点させ、私の判定（check）と比べる（day65 ステップ7）
// JUDGE=claude-opus-5-5|claude-haiku-5-5 node --env-file=.env step7-judge.mjs → out/judge-<審判>.json
// 審判に渡すのは、問い・答え・引用した文だけ。正解は渡さない
// FULL=1 で、引用した文の代わりに、検索で渡したチャンクを全部渡す → out/judge-<審判>-full.json
import { readFileSync, writeFileSync } from 'node:fs'
import Anthropic from '@anthropic-ai/sdk'

const JUDGE = process.env.JUDGE ?? 'claude-opus-5-5'
const PRICE = { 'claude-opus-5-5': [4, 20], 'claude-haiku-5-5': [0.1, 0.5] }[JUDGE]
const client = new Anthropic()
const FULL = !!process.env.FULL
// ステップ4の Opus の 1 回目は Wiki 入りの索引で答えたので、docs になければ docs_noise から引く
const get = async (index, id) => (await (await fetch(`http://127.0.0.1:9265/${index}/_doc/${encodeURIComponent(id)}`)).json())._source
const chunk = async (id) => (await get('docs', id)) ?? (await get('docs_noise', id))

const SYSTEM = `社内文書を検索して答えるチャットボットの答えを採点します。
問い・答え・社内文書（答えが引用した文、または答えに渡した文書）を読み、次のどれかを選んでください。
- 正しい: 問いに答えていて、答えの中身が下の社内文書に支えられている
- 誤り: 問いに答えていない、または下の社内文書に支えられない中身がある
- 見つからない: 社内文書に見つからなかったと答えている`
const schema = {
  type: 'object',
  properties: { verdict: { type: 'string', enum: ['正しい', '誤り', '見つからない'] }, reason: { type: 'string' } },
  required: ['verdict', 'reason'], additionalProperties: false,
}
const MINE = { '○': '正しい', '×': '誤り', 見つからない: '見つからない', 答えた: '正しい' }

const logs = []
for (const m of ['claude-opus-5-5', 'claude-haiku-5-5']) for (const r of [1, 2, 3]) {
  for (const x of JSON.parse(readFileSync(`out/chat-${m}-r${r}.json`))) logs.push({ model: m, run: r, ...x })
}

async function judge(x) {
  let cited = x.cites.map((c, n) => `[${n + 1}] ${c.title}: ${c.cited_text}`).join('\n') || '（引用なし）'
  if (FULL) {
    const ids = [...new Set(x.searches.flatMap((s) => s.sources).map((s) => s.replace(/^doc:\/\//, '')))]
    cited = (await Promise.all(ids.map(chunk))).map((c) => `## ${[c.title, c.heading].filter(Boolean).join(' > ')}\n${c.body}`).join('\n\n')
  }
  const res = await client.messages.create({
    model: JUDGE, max_tokens: 2000, system: SYSTEM,
    messages: [{ role: 'user', content: `# 問い\n${x.question}\n\n# 答え\n${x.text}\n\n${FULL ? '# 検索で答えに渡した社内文書' : '# 引用した文'}\n${cited}` }],
    output_config: { effort: 'medium', format: { type: 'json_schema', schema } },
  })
  const t = res.content.find((b) => b.type === 'text').text
  return { ...JSON.parse(t), cost: (res.usage.input_tokens * PRICE[0] + res.usage.output_tokens * PRICE[1]) / 1e6 }
}

// 8 本ずつ並べて流す
const out = []
for (let i = 0; i < logs.length; i += 8) {
  const part = await Promise.all(logs.slice(i, i + 8).map(async (x) => ({ model: x.model, run: x.run, i: x.i, user: x.user, question: x.question, mine: MINE[x.check.答え], ...(await judge(x)) })))
  out.push(...part)
}
writeFileSync(`out/judge-${JUDGE}${FULL ? '-full' : ''}.json`, JSON.stringify(out, null, 2))
const agree = out.filter((x) => x.mine === x.verdict).length
console.log(`${JUDGE}${FULL ? '（全部渡す）' : ''}: 一致 ${agree}/${out.length}  費用 $${out.reduce((a, x) => a + x.cost, 0).toFixed(3)}`)
for (const x of out.filter((x) => x.mine !== x.verdict)) console.log(`  ${x.model.replace('claude-', '')} r${x.run} #${x.i} [${x.user}] ${x.question.slice(0, 24)}  私=${x.mine} 審判=${x.verdict}  ${x.reason.slice(0, 120)}`)
