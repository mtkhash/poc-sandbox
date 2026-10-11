import * as Sentry from '@sentry/react'

// Go API（day006/api）との通信。レスポンスの形はGoの Link 構造体のJSONタグに合わせる
export type Link = {
  code: string
  url: string
  clicks: number
  createdAt: string // ISO 8601（JSONに日付型はないので文字列で届く）
  expiresAt: string | null // 有効期限（day11）。nullなら無期限。画面ではまだ使っていない
}

// day12: apiが応答できない（届かない・止まっている）失敗だけをSentryに送る。画面にはエラーを出して受け止めるので、
// 送らないとどこにも残らない（apiが止まるとnginxが502を返し、apiのSentryにも届かない）。
// - 送る: 通信自体の失敗、502・503・504（nginxがapiにつなげない・待ちきれない）
// - 送らない: 500（apiが自分でSentryに送っている。送ると同じ失敗が2件になる）、4xx（利用者側の誤り）
// fingerprintで、どの画面操作（パス）で起きても、失敗の種類ごとに1件のIssueにまとめる
const gatewayStatuses = [502, 503, 504]

function reportApiUnavailable(method: string, path: string, kind: string, requestId: string | null) {
  Sentry.withScope((scope) => {
    scope.setFingerprint(['api-unavailable', kind])
    scope.setTag('api.method', method)
    // 短縮コード（/api/links/{code}）はIssueのタグが増えすぎないよう {code} にする
    scope.setTag('api.path', path.replace(/^\/api\/links\/.+$/, '/api/links/{code}'))
    if (requestId) scope.setTag('request_id', requestId)
    Sentry.captureException(new Error(`APIが応答できません（${kind}）`))
  })
}

// エラー時、APIは {"error": "..."} を返すのでそのメッセージを使う
async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const method = init?.method ?? 'GET'
  let res: Response
  try {
    res = await fetch(path, init)
  } catch {
    // fetchはHTTPのエラー（404や500）では例外を投げず、通信自体の失敗でだけ投げる
    reportApiUnavailable(method, path, 'network', null)
    throw new Error('APIに接続できません')
  }
  if (gatewayStatuses.includes(res.status)) {
    reportApiUnavailable(method, path, String(res.status), res.headers.get('X-Request-ID'))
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
