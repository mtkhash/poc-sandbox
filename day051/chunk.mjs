// README と day33 のドキュメントをチャンクに区切る
import { readFileSync, readdirSync, existsSync } from 'node:fs'
import { join, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
import YAML from 'yaml'

export const ROOT = join(dirname(fileURLToPath(import.meta.url)), '..')
const SKIP_HEADINGS = new Set(['ステータス'])

// コードブロックの中の # を見出しと間違えないように、行ごとに見ていく
export function splitSections(md, { depth = 3 } = {}) {
  const sections = []
  let title = ''
  let h2 = ''
  let cur = { heading: '', lines: [] }
  let fence = false
  const flush = () => {
    if (cur.lines.join('').trim()) sections.push({ heading: cur.heading, body: cur.lines.join('\n').trim() })
  }
  for (const line of md.split('\n')) {
    if (line.startsWith('```')) fence = !fence
    const m = fence ? null : line.match(/^(#{1,3}) +(.+)$/)
    if (m && m[1].length === 1 && !title) {
      title = m[2].trim()
    } else if (m && m[1].length === 2) {
      flush()
      h2 = m[2].trim()
      cur = { heading: h2, lines: [] }
    } else if (m && m[1].length === 3 && depth >= 3) {
      flush()
      cur = { heading: `${h2} > ${m[2].trim()}`, lines: [] }
    } else {
      cur.lines.push(line)
    }
  }
  flush()
  return { title, sections: sections.filter((s) => !SKIP_HEADINGS.has(s.heading)) }
}

// 段落をつないで maxChars 以下にする。1段落が長ければ行で、1行が長ければ文字数で切る
export function splitBody(body, maxChars) {
  const pieces = []
  for (const para of body.split(/\n{2,}/)) {
    if (para.length <= maxChars) { pieces.push(para); continue }
    for (const line of para.split('\n')) {
      for (let i = 0; i < line.length; i += maxChars) pieces.push(line.slice(i, i + maxChars))
    }
  }
  const out = []
  let cur = ''
  for (const p of pieces) {
    if (cur && cur.length + p.length + 2 > maxChars) { out.push(cur); cur = '' }
    cur = cur ? `${cur}\n\n${p}` : p
  }
  if (cur.trim()) out.push(cur)
  return out
}

function readmes() {
  return readdirSync(ROOT)
    .filter((d) => /^day\d{3}$/.test(d) && d !== 'day051' && existsSync(join(ROOT, d, 'README.md')))
    .sort()
    .map((d) => ({ day: `day${Number(d.slice(3))}`, md: readFileSync(join(ROOT, d, 'README.md'), 'utf8') }))
}

function mdxToText(src) {
  return src
    .replace(/^---\n[\s\S]*?\n---\n/, '')
    .replace(/^import .*$/gm, '')
    .replace(/^<\/?[A-Za-z].*$/gm, '')
    .replace(/^:::.*$/gm, '')
}

function guides() {
  const out = []
  for (const [version, dir] of [['v2', 'day033/site/docs'], ['v1', 'day033/site/versioned_docs/version-v1']]) {
    for (const f of ['intro.mdx', 'rate-limit.mdx', 'errors.mdx']) {
      out.push({ version, page: f, md: mdxToText(readFileSync(join(ROOT, dir, f), 'utf8')) })
    }
  }
  return out
}

// 生成された .api.mdx は仕様の圧縮文字列と部品のタグなので、元の仕様から文章を作る
function operations() {
  const out = []
  for (const version of ['v2', 'v1']) {
    const spec = YAML.parse(readFileSync(join(ROOT, `products/sns/api/oapi/${version}.yaml`), 'utf8'))
    const deref = (o) => (o?.$ref ? o.$ref.split('/').slice(1).reduce((a, k) => a[k], spec) : o)
    const fields = (schema) => {
      const s = deref(schema)
      if (!s) return []
      if (s.allOf) return s.allOf.flatMap(fields)
      if (s.type === 'array' || s.items) return fields(s.items)
      return Object.entries(s.properties ?? {}).map(([k, v]) => {
        const p = deref(v)
        const inner = p.items ? deref(p.items) : p
        const nested = inner?.properties ? `（${Object.keys(inner.properties).join('・')}）` : ''
        return `${k}${nested}${p.description ? `: ${p.description}` : ''}`
      })
    }
    for (const [path, item] of Object.entries(spec.paths)) {
      for (const [method, op] of Object.entries(item)) {
        if (!op.operationId) continue
        const params = (op.parameters ?? []).map(deref).map((p) => `${p.name}${p.description ? `: ${p.description}` : ''}`)
        const req = fields(op.requestBody?.content?.['application/json']?.schema)
        const res = fields(deref(Object.entries(op.responses).find(([c]) => c.startsWith('2'))?.[1])?.content?.['application/json']?.schema)
        const body = [
          op.description,
          params.length && `パラメーター: ${params.join(' / ')}`,
          req.length && `送る項目: ${req.join(' / ')}`,
          res.length && `返る項目: ${res.join(' / ')}`,
        ].filter(Boolean).join('\n')
        out.push({
          source: 'docs', day: 'day33', version,
          title: `API リファレンス ${version}`,
          heading: `${op.operationId} ${method.toUpperCase()} ${path} ${op.summary ?? ''}`.trim(),
          body,
        })
      }
    }
  }
  return out
}

export function loadChunks({ maxChars = 500, depth = 3 } = {}) {
  const chunks = []
  for (const { day, md } of readmes()) {
    const { title, sections } = splitSections(md, { depth })
    for (const s of sections) {
      for (const body of splitBody(s.body, maxChars)) {
        chunks.push({ source: 'readme', day, version: null, title, heading: s.heading, body })
      }
    }
  }
  for (const { version, md } of guides()) {
    const { title, sections } = splitSections(md, { depth })
    for (const s of sections) {
      for (const body of splitBody(s.body, maxChars)) {
        chunks.push({ source: 'docs', day: 'day33', version, title: `${title}（${version}）`, heading: s.heading, body })
      }
    }
  }
  chunks.push(...operations())
  return chunks
}

export const passageOf = (c) => `${c.title} ${c.heading}\n${c.body}`
