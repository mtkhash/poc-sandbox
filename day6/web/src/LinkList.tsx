import { useState } from 'react'
import { shortUrl, type Link } from './api'

type Props = {
  links: Link[]
  highlightCode: string | null
  onDelete: (code: string) => void
}

const dateFormat = new Intl.DateTimeFormat('ja-JP', { dateStyle: 'short', timeStyle: 'short' })

export function LinkList({ links, highlightCode, onDelete }: Props) {
  if (links.length === 0) {
    return <p className="empty">まだ短縮URLはありません</p>
  }
  return (
    <ul className="link-list">
      {/* key: Reactが「どの行がどのデータか」を見分ける目印。削除や先頭追加で行がずれても正しく差分更新される */}
      {links.map((link) => (
        <LinkItem
          key={link.code}
          link={link}
          highlight={link.code === highlightCode}
          onDelete={onDelete}
        />
      ))}
    </ul>
  )
}

type ItemProps = {
  link: Link
  highlight: boolean
  onDelete: (code: string) => void
}

function LinkItem({ link, highlight, onDelete }: ItemProps) {
  // 「コピーしました」の表示は行ごとの状態なので、一覧全体ではなく各行のコンポーネントに持たせる
  const [copied, setCopied] = useState(false)
  const short = shortUrl(link.code)

  async function handleCopy() {
    await navigator.clipboard.writeText(short)
    setCopied(true)
    setTimeout(() => setCopied(false), 1500)
  }

  function handleDelete() {
    if (window.confirm(`${short} を削除しますか？`)) {
      onDelete(link.code)
    }
  }

  return (
    <li className={highlight ? 'link-item highlight' : 'link-item'}>
      <div className="link-main">
        <a className="short" href={short} target="_blank" rel="noreferrer">
          {short}
        </a>
        <span className="original" title={link.url}>
          {link.url}
        </span>
      </div>
      <div className="link-meta">
        <span className="clicks">{link.clicks} クリック</span>
        <time dateTime={link.createdAt}>{dateFormat.format(new Date(link.createdAt))}</time>
      </div>
      <div className="link-actions">
        <button type="button" onClick={handleCopy}>
          {copied ? 'コピーしました' : 'コピー'}
        </button>
        <button type="button" className="danger" onClick={handleDelete}>
          削除
        </button>
      </div>
    </li>
  )
}
