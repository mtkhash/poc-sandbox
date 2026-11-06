// day51 と同じチャンクを使う（day051 で npm install が要る）。day52 の README は入れない
import { loadChunks } from '../day051/chunk.mjs'

export const SOLR = 'http://localhost:8952/solr/chunks'
export const ES = 'http://localhost:9252'

export const chunks = () => loadChunks().filter((c) => c.day !== 'day52').map((c, i) => ({ id: String(i + 1), ...c, version: c.version ?? 'none' }))

export const json = async (url, body, method = 'POST') => {
  const res = await fetch(url, {
    method,
    headers: { 'content-type': 'application/json' },
    body: body === undefined ? undefined : typeof body === 'string' ? body : JSON.stringify(body),
  })
  if (!res.ok) throw new Error(`${res.status} ${url}: ${(await res.text()).slice(0, 300)}`)
  return res.json()
}

// Solr のマージ。空の JSON や {"optimize":{}} では動かず、XML の <optimize/> を送る
export const solrOptimize = async () => {
  const res = await fetch(`${SOLR}/update`, { method: 'POST', headers: { 'content-type': 'text/xml' }, body: '<optimize maxSegments="1" waitSearcher="true"/>' })
  if (!res.ok) throw new Error(`optimize ${res.status}`)
}
