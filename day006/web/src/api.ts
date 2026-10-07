// Go API（day006/api）との通信。レスポンスの形はGoの Link 構造体のJSONタグに合わせる
export type Link = {
  code: string
  url: string
  clicks: number
  createdAt: string // ISO 8601（JSONに日付型はないので文字列で届く）
  expiresAt: string | null // 有効期限（day11）。nullなら無期限。画面ではまだ使っていない
}

// エラー時、APIは {"error": "..."} を返すのでそのメッセージを使う
async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, init)
  } catch {
    // fetchはHTTPのエラー（404や500）では例外を投げず、通信自体の失敗でだけ投げる
    throw new Error('APIに接続できません')
  }
  if (!res.ok) {
    const body = await res.json().catch(() => null)
    throw new Error(body?.error ?? `APIエラー（${res.status}）`)
  }
  // 204 No Content は本文がないので res.json() を呼ぶと失敗する
  return (res.status === 204 ? undefined : await res.json()) as T
}

export function listLinks(): Promise<Link[]> {
  return request('/api/links')
}

export function createLink(url: string): Promise<Link> {
  return request('/api/links', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ url }),
  })
}

export function deleteLink(code: string): Promise<void> {
  return request(`/api/links/${encodeURIComponent(code)}`, { method: 'DELETE' })
}

// 短縮URLはフロントと同じオリジンの /{code}（開発中はViteのプロキシ、本番はnginxがAPIに転送する）
export function shortUrl(code: string): string {
  return `${window.location.origin}/${code}`
}
