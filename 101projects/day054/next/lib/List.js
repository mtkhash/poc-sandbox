// ほかの構成と同じ形の一覧。<a> にしたのは、A・B と同じく1ページずつ HTML を読ませて比べるため（next/link の先読みを入れない）
export default function List({ items }) {
  return <ul className="list">{items.map((a) => <li key={a.slug}><time>{a.date}</time> <a href={`/${a.category}/${a.slug}/`}>{a.title}</a></li>)}</ul>;
}
