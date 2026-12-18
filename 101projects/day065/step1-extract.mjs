// PDF から文字を抜き出し、正解（HTML の innerText）と比べる（day65 ステップ1）
// 方法: pdf.js（unpdf）・pdftotext（既定）・pdftotext -layout
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs'
import { execFileSync } from 'node:child_process'
import { join } from 'node:path'
import { extractText, getDocumentProxy } from 'unpdf'
import { diffChars } from 'diff'
import { DIR, loadDocs, normalize } from './docs.mjs'

const docs = loadDocs().filter((d) => d.format === 'pdf')
const methods = {
  pdfjs: async (id) => {
    const pdf = await getDocumentProxy(new Uint8Array(readFileSync(join(DIR, 'out/pdf', `${id}.pdf`))))
    const { text } = await extractText(pdf, { mergePages: false })
    return text.join('\n')
  },
  pdftotext: async (id) => poppler(['pdftotext', `pdf/${id}.pdf`, '-']),
  layout: async (id) => poppler(['pdftotext', '-layout', `pdf/${id}.pdf`, '-']),
}
// pdf.js は一部の漢字を康熙部首（U+2F00–）・CJK 部首補助（U+2E80–）の字で返す
// NFKC だけと、NFKC ＋ 部首補助の表（docs.mjs の normalize）。正解の側にも同じ正規化をかけて比べる
methods['pdfjs+NFKC'] = async (id) => (await methods.pdfjs(id)).normalize('NFKC')
methods['pdfjs+正規化'] = async (id) => normalize(await methods.pdfjs(id))
const truthOf = { 'pdfjs+NFKC': (s) => s.normalize('NFKC'), 'pdfjs+正規化': normalize }
const radicals = (s) => (s.match(/[\u2E80-\u2FDF]/g) ?? []).length
function poppler(args) {
  return execFileSync('docker', ['run', '--rm', '-v', `${join(DIR, 'out')}:/w`, 'day065-poppler', ...args], { encoding: 'utf8' })
}

const strip = (s) => s.replace(/\s+/g, '')
// 文（。で切る）が、空白を除いた抜き出しの中にそのまま続いて残っているか
const sentences = (s) => s.split(/(?<=。)|\n/).map(strip).filter((x) => x.length >= 8)
// 表の行: セルが1つの行に、順に並んでいるか
function tableRows(md) {
  return md.split('\n')
    .filter((l) => /^\|/.test(l) && !/^\|[-| ]+\|$/.test(l))
    .map((l) => l.split('|').slice(1, -1).map((c) => c.trim()))
}
const rowOnOneLine = (lines, cells) => lines.some((line) => {
  let i = 0
  for (const c of cells) { i = line.indexOf(c, i); if (i < 0) return false; i += c.length }
  return true
})

const rows = []
for (const [name, fn] of Object.entries(methods)) {
  mkdirSync(join(DIR, 'out/text', name), { recursive: true })
  const sum = { rad: 0, chars: 0, common: 0, extra: 0, sent: 0, sentOk: 0, rows: 0, rowsOk: 0, hf: 0 }
  for (const doc of docs) {
    const text = await fn(doc.id)
    writeFileSync(join(DIR, 'out/text', name, `${doc.id}.txt`), text)
    const truth = (truthOf[name] ?? ((s) => s))(readFileSync(join(DIR, 'out/truth', `${doc.id}.txt`), 'utf8'))
    for (const part of diffChars(strip(truth), strip(text))) {
      if (part.added) sum.extra += part.value.length
      else if (!part.removed) sum.common += part.value.length
    }
    sum.chars += strip(truth).length
    const flat = strip(text)
    for (const s of sentences(truth)) { sum.sent++; if (flat.includes(s)) sum.sentOk++ }
    const lines = text.split('\n')
    sum.rad += radicals(text)
    for (const cells of tableRows((truthOf[name] ?? ((s) => s))(doc.md))) { sum.rows++; if (rowOnOneLine(lines, cells)) sum.rowsOk++ }
    sum.hf += lines.map(strip).filter((l) => /ExampleHoldings株式会社$|ExampleHoldings株式会社(社内|社外秘)|^(株式会社)?(社内|社外秘)$|\d+\/\d+$/.test(l)).length
  }
  rows.push({
    方法: name,
    '部首の字': sum.rad,
    '字の一致': `${(100 * sum.common / sum.chars).toFixed(1)}%`,
    '余分な字': sum.extra,
    '文が続いて残る': `${sum.sentOk}/${sum.sent}`,
    '表の行が1行に': `${sum.rowsOk}/${sum.rows}`,
    'ヘッダー・フッターの行': sum.hf,
  })
}
console.table(rows)
