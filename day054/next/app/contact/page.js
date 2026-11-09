import { Suspense } from 'react';
import { connection } from 'next/server';
import { token } from '@/lib/contact';

// 問い合わせのフォーム（day54 ステップ6）。開くたびに時刻と署名を埋めるので、作り置きにしない（connection）
export default function ContactPage({ searchParams }) {
  return <><h1>お問い合わせ</h1><Suspense fallback={<p>読み込み中…</p>}><Form searchParams={searchParams} /></Suspense></>;
}

async function Form({ searchParams }) {
  await connection();
  const q = await searchParams;
  if (q.sent) return <p className="ok">送信しました。</p>;
  const { ts, sig } = token();
  return (
    <form method="post" action="/api/contact/">
      {q.error && <p className="ng">送れませんでした（{String(q.error)}）</p>}
      <input type="hidden" name="ts" value={ts} /><input type="hidden" name="sig" value={sig} />
      <p><label>お名前 <input name="name" required /></label></p>
      <p><label>メール <input name="email" type="email" required /></label></p>
      <p><label>内容 <textarea name="message" required maxLength={2000} /></label></p>
      <p className="hp" aria-hidden="true"><label>Web サイト <input name="website" tabIndex={-1} autoComplete="off" /></label></p>
      <p><button>送る</button></p>
    </form>
  );
}
