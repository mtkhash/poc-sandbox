// 架空の会社 Example Holdings の社内文書を読む（day65 ステップ1）
import { readFileSync, readdirSync } from 'node:fs'
import { join, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
import YAML from 'yaml'

export const DIR = dirname(fileURLToPath(import.meta.url))

// DOCS_DIR で文書のフォルダを替えられる（ステップ5の実験で、docs/ を書き換えずに写しを使う）
export function loadDocs(dir = process.env.DOCS_DIR ?? join(DIR, 'docs')) {
  return readdirSync(dir)
    .filter((f) => f.endsWith('.md'))
    .sort()
    .map((f) => {
      const src = readFileSync(join(dir, f), 'utf8')
      const [, fm, md] = src.match(/^---\n([\s\S]*?)\n---\n([\s\S]*)$/)
      return { ...YAML.parse(fm), md }
    })
}

// 区分の表示（情報セキュリティ基本方針 SEC-01 の区分）。all は「社内」、それ以外は「社外秘」
export const label = (doc) => (doc.groups.includes('all') ? '社内' : '社外秘')

// PDF から抜いた字を検索に入れる前の正規化（day65 ステップ1）
// pdf.js は一部の漢字を康熙部首（U+2F00–）・CJK 部首補助（U+2E80–）の字で返す。
// 康熙部首は NFKC で普通の漢字に戻るが、部首補助の ⻑・⺠ などは NFKC の対応がないので表で直す
const RADICAL_SUPPLEMENT = { '⻑': '長', '⺠': '民', '⻤': '鬼', '⻘': '青', '⻝': '食', '⻄': '西', '⻣': '骨' }
export const normalize = (s) => s.normalize('NFKC').replace(/[⺀-⻿]/g, (c) => RADICAL_SUPPLEMENT[c] ?? c)
