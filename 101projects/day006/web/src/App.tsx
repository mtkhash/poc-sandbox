import { useCallback, useEffect, useState } from 'react'
import { deleteLink, listLinks, type Link } from './api'
import { LinkList } from './LinkList'
import { showSentryTest } from './sentry'
import { SentryTest } from './SentryTest'
import { ShortenForm } from './ShortenForm'
import './App.css'

function App() {
  const [links, setLinks] = useState<Link[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  // 作ったばかりの行を目立たせる
  const [highlightCode, setHighlightCode] = useState<string | null>(null)

  // stateの更新はすべてAPIの応答後（then/catchの中）に行う。effectの中で同期的にsetStateすると
  // 余計な再描画が連鎖するため（oxlintの react/set-state-in-effect が検出する）
  const refresh = useCallback(() => {
    listLinks()
      .then((links) => {
        setLinks(links)
        setError(null)
      })
      .catch((err: Error) => setError(err.message))
      .finally(() => setLoading(false))
  }, [])

  useEffect(() => {
    // 初回表示時に一覧を取得する
    refresh()
    // 短縮URLを別タブで開いて戻ってきた時に、増えたクリック数を反映する
    window.addEventListener('focus', refresh)
    // コンポーネントが消える時にリスナーを外す（StrictModeでは開発中に2回実行されるので、外さないと二重登録になる）
    return () => window.removeEventListener('focus', refresh)
  }, [refresh])

  function handleCreated(link: Link) {
    // 一覧を取り直さず、返ってきた1件を先頭に足す（stateは直接書き換えず、新しい配列を作る）
    setLinks((prev) => [link, ...prev])
    setHighlightCode(link.code)
  }

  async function handleDelete(code: string) {
    try {
      await deleteLink(code)
      setLinks((prev) => prev.filter((l) => l.code !== code))
    } catch (err) {
      setError((err as Error).message)
    }
  }

  return (
    <main>
      <h1>URL短縮</h1>
      <ShortenForm onCreated={handleCreated} />

      <section>
        <div className="list-header">
          <h2>発行済み</h2>
          <button type="button" onClick={refresh}>
            更新
          </button>
        </div>
        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
        {loading ? (
          <p className="empty">読み込み中…</p>
        ) : (
          <LinkList links={links} highlightCode={highlightCode} onDelete={handleDelete} />
        )}
      </section>

      {showSentryTest && <SentryTest />}
    </main>
  )
}

export default App
