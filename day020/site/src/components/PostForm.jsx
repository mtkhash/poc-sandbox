import { useState } from 'react';

const EMPTY = { name: '', body: '', delete_key: '' };

// 投稿フォームの島。day19 の App.jsx から、一覧を読む部分を抜いたもの（一覧はビルドの時に HTML になっている）
export default function PostForm() {
  const [form, setForm] = useState(EMPTY);
  const [errors, setErrors] = useState({});
  const [sending, setSending] = useState(false);
  const [mine, setMine] = useState([]);   // 送った投稿。ページは次のビルドまで古いので、この島の中にだけ出す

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
        const { _id } = await res.json();
        setMine([{ _id, name: form.name.trim() || '名無しさん', body: form.body.trim() }, ...mine]);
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
      {mine.map((p) => (
        <article key={p._id} className="mine">
          <header><strong>{p.name}</strong><span>（送信済み。一覧には次のビルドで載る）</span></header>
          <p className="body">{p.body}</p>
        </article>
      ))}
    </>
  );
}
