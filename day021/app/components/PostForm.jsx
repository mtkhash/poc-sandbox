'use client';
// ブラウザでも動く部品（Client Component）。useActionState で Server Action の戻り値（エラー）を受け取る。
// JS が読み込まれる前・切られている時も、<form action> が普通の POST として送られる（Next.js がページごと作り直して返す）
import { useActionState } from 'react';
import { createPost } from '@/app/actions';

export default function PostForm() {
  const [state, action, pending] = useActionState(createPost, {});
  const e = state.errors ?? {};
  // 投稿できたら key を変えてフォームを作り直し、中身を空にする
  return (
    <form action={action} key={state.ok ? Date.now() : 'form'}>
      <input name="name" placeholder="名前（空なら名無しさん）" defaultValue={state.values?.name} />
      {e.name && <p className="error">{e.name}</p>}
      <textarea name="body" placeholder="本文" defaultValue={state.values?.body} />
      {e.body && <p className="error">{e.body}</p>}
      <input name="delete_key" type="password" placeholder="削除キー（空なら消せない）" />
      {e.delete_key && <p className="error">{e.delete_key}</p>}
      {e.request && <p className="error">{e.request}</p>}
      <button disabled={pending}>{pending ? '送信中…' : '投稿する'}</button>
    </form>
  );
}
