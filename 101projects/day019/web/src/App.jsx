import { useEffect, useState } from 'react'

const EMPTY = { name: '', body: '', delete_key: '' }

// day18 の posts/index.blade.php（一覧＋投稿フォーム）に当たる。サーバーから受け取るのは JSON だけで、HTML はここで組み立てる
export default function App() {
  const [posts, setPosts] = useState([])
  const [next, setNext] = useState(null)
  const [form, setForm] = useState(EMPTY)
  const [errors, setErrors] = useState({})   // 422 の {errors}。Laravel ではセッションに入れて次の表示で出していた
  const [sending, setSending] = useState(false)

  // before がなければ最新の20件で置き換え、あれば後ろに足す（もっと読む）
  async function load(before) {
    const res = await fetch(before ? `/api/posts?before=${before}` : '/api/posts')
    if (!res.ok) return setErrors({ request: '一覧を読めませんでした' })
    const data = await res.json()
    setPosts((prev) => (before ? [...prev, ...data.posts] : data.posts))
    setNext(data.next)
  }

  useEffect(() => { load() }, [])

  async function submit(e) {
    e.preventDefault()   // ブラウザのページ移動（フォームの送信）を止め、fetch で送る
    setSending(true)
    try {
      const res = await fetch('/api/posts', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(form),
      })
      if (res.status === 201) {
        setForm({ ...form, body: '' })   // 名前と削除キーは残す（day17 の Cookie に名前を覚えさせたのと同じ気づかい）
        setErrors({})
        await load()
      } else {
        setErrors((await res.json().catch(() => null))?.errors ?? { request: `送れませんでした（${res.status}）` })
      }
    } catch {
      setErrors({ request: 'サーバーにつながりません' })
    } finally {
      setSending(false)
    }
  }

  async function remove(id) {
    const key = window.prompt('削除キーを入れてください')
    if (key === null) return
    const res = await fetch(`/api/posts/${id}`, {
      method: 'DELETE',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ delete_key: key }),
    })
    if (res.status === 204) setPosts(posts.filter((p) => p._id !== id))
    else window.alert((await res.json().catch(() => null))?.errors?.delete ?? '削除できませんでした')
  }

  const field = (name) => ({ value: form[name], onChange: (e) => setForm({ ...form, [name]: e.target.value }) })

  return (
    <main>
      <h1>掲示板</h1>
      <form onSubmit={submit}>
        <input placeholder="名前（なければ名無しさん）" maxLength={30} {...field('name')} />
        {errors.name && <p className="error">{errors.name}</p>}
        <textarea placeholder="本文" maxLength={500} required {...field('body')} />
        {errors.body && <p className="error">{errors.body}</p>}
        <input placeholder="削除キー（任意）" type="password" maxLength={16} {...field('delete_key')} />
        {errors.delete_key && <p className="error">{errors.delete_key}</p>}
        {errors.request && <p className="error">{errors.request}</p>}
        <button disabled={sending}>{sending ? '送信中…' : '投稿する'}</button>
      </form>

      {posts.map((p) => (
        <article key={p._id} id={`post-${p._id}`}>
          <header>
            <strong>{p.name}</strong>
            <time dateTime={p.created_at}>{new Date(p.created_at).toLocaleString('ja-JP')}</time>
            <button onClick={() => remove(p._id)}>削除</button>
          </header>
          {/* {} の中の文字列は、React が文字として DOM に入れる（day18 の Blade の {{ }} に当たる） */}
          <p className="body">{p.body}</p>
        </article>
      ))}
      {next && <button onClick={() => load(next)}>もっと読む</button>}
    </main>
  )
}
