// 文書をチャンクに区切る（day65 ステップ1）
// md は day51 と同じく見出し（##・###）で分け、500 字に収める。
// pdf は pdf.js で抜いて正規化し、全ページに出る行（ヘッダー・フッター）を消してから 500 字で区切る（見出しは分からない）
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { extractText, getDocumentProxy } from 'unpdf'
import { splitSections, splitBody } from '../day051/chunk.mjs'
import { DIR, loadDocs, normalize } from './docs.mjs'

export async function pdfPages(id) {
  const pdf = await getDocumentProxy(new Uint8Array(readFileSync(join(DIR, 'out/pdf', `${id}.pdf`))))
  const { text } = await extractText(pdf, { mergePages: false })
  return text.map(normalize)
}

// 数字を # にした行が 3 本以上の文書に出れば、ヘッダー・フッターとみなす（本文の行は文書をまたいで同じにならない）。
// 「全ページの半分以上」にすると、社外秘の PDF（3本）のヘッダーが残った
// フッターの「題 # / #」は文書ごとに違うので、数える時も比べる時も、題を「題」に置き換える
function boilerplate(pagesByDoc, titles) {
  const key = (title, l) => l.replace(title, '題').trim().replace(/\d+/g, '#')
  const docs = new Map()
  for (const [id, ps] of pagesByDoc) {
    for (const k of new Set(ps.flatMap((p) => p.split('\n')).map((l) => key(titles.get(id), l)))) docs.set(k, (docs.get(k) ?? 0) + 1)
  }
  const common = new Set([...docs].filter(([k, n]) => k && n >= 3).map(([k]) => k))
  return (id, title, line) => common.has(key(title, line))
}

export async function loadChunks({ maxChars = 500 } = {}) {
  const docs = loadDocs()
  const pagesByDoc = new Map()
  for (const d of docs.filter((d) => d.format === 'pdf')) pagesByDoc.set(d.id, await pdfPages(d.id))
  const isBoiler = boilerplate(pagesByDoc, new Map(docs.map((d) => [d.id, d.title])))
  const chunks = []
  for (const doc of docs) {
    const base = { doc_id: doc.id, title: doc.title, groups: doc.groups, format: doc.format }
    if (doc.format === 'pdf') {
      const text = pagesByDoc.get(doc.id)
        .map((p) => p.split('\n').filter((l) => !isBoiler(doc.id, doc.title, l)).join('\n'))
        .join('\n')
        .replace(new RegExp(`^${doc.title}\n`), '')
      // pdf.js は見た目の行ごとに改行する。折り返しで切れた行（その文書の長い行の 9 割以上の長さ）だけを次の行につなぐ。
      // 。で終わらない行を全部つなぐと、見出しが本文にくっつき、表の行の区切りも消える
      const lines = text.split('\n')
      const lens = lines.map((l) => l.length).sort((a, b) => a - b)
      const wrap = lens[Math.floor(lens.length * 0.95)] * 0.9
      const paras = lines.map((l) => l + (l.length >= wrap && !l.endsWith('。') ? '' : '\n')).join('').replace(/\n/g, '\n\n')
      splitBody(paras, maxChars).forEach((body, i) => chunks.push({ ...base, heading: '', body, no: i }))
    } else {
      const { sections } = splitSections(doc.md)
      let no = 0
      for (const s of sections) for (const body of splitBody(s.body, maxChars)) chunks.push({ ...base, heading: s.heading, body, no: no++ })
    }
  }
  return chunks
}

export const passageOf = (c) => `${c.title} ${c.heading}\n${c.body}`
