import { useEffect, useState } from 'react';

const EMPTY = { name: '', body: '', delete_key: '' };

// 投稿フォームの島。day19 の App.jsx から、一覧を読む部分を抜いたもの（一覧はビルドの時に HTML になっている）
// since はビルドした時の最新の _id。それより新しい投稿だけを API から読み、HTML の一覧の上に足す
export default function PostForm({ since }) {
  const [form, setForm] = useState(EMPTY);
  const [errors, setErrors] = useState({});
  const [sending, setSending] = useState(false);
  const [newer, setNewer] = useState([]);   // ビルドの後に入った投稿。次のビルドで HTML の一覧に載るまで、ここに出す

  async function loadNewer() {
    const res = await fetch('/api/posts').catch(() => null);
    // 読めなくても、HTML の一覧はもう出ている。API のない場所（Pages）で HTML が 200 で返った時も、JSON でなければ諦める
    const data = res?.ok ? await res.json().catch(() => null) : null;
    if (!data) return;
    const { posts } = data;
    // ObjectId は同じ長さの16進数なので、文字列で比べると作った順になる
    setNewer(since ? posts.filter((p) => p._id > since) : posts);
  }

  useEffect(() => { loadNewer(); }, []);

  async function submit(e) {
    e.preventDefault();
    setSending(true);
    try {
      const res = await fetch('/api/posts', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(form),
      });
      if (res.status === 201) {
        await loadNewer();
        setForm({ ...form, body: '' });
        setErrors({});
      } else {
        setErrors((await res.json().catch(() => null))?.errors ?? { request: `送れませんでした（${res.status}）` });
      }
    } catch {
      setErrors({ request: 'サーバーにつながりません' });
    } finally {
      setSending(false);
    }
  }

  const field = (name) => ({ value: form[name], onChange: (e) => setForm({ ...form, [name]: e.target.value }) });

  return (
    <>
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
      {newer.map((p) => (
        <article key={p._id} className="newer">
          <header><strong>{p.name}</strong><span>（ビルドの後の投稿。API から読んだ）</span></header>
          <p className="body">{p.body}</p>
        </article>
      ))}
    </>
  );
}
