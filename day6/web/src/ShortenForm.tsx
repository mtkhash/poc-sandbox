import { useState, type FormEvent } from 'react'
import { createLink, type Link } from './api'

type Props = {
  onCreated: (link: Link) => void
}

export function ShortenForm({ onCreated }: Props) {
  const [url, setUrl] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function handleSubmit(e: FormEvent<HTMLFormElement>) {
    // フォーム送信によるページ遷移（リロード）を止め、fetchで送る
    e.preventDefault()
    setSubmitting(true)
    setError(null)
    try {
      const link = await createLink(url.trim())
      onCreated(link)
      setUrl('')
    } catch (err) {
      setError((err as Error).message)
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form className="shorten-form" onSubmit={handleSubmit}>
      <input
        type="url"
        required
        placeholder="https://example.com/very/long/url"
        aria-label="短縮するURL"
        value={url}
        onChange={(e) => setUrl(e.target.value)}
        disabled={submitting}
      />
      <button type="submit" disabled={submitting || url.trim() === ''}>
        {submitting ? '作成中…' : '短縮する'}
      </button>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
    </form>
  )
}
