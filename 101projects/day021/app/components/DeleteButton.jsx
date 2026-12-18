'use client';
import { useTransition } from 'react';
import { deletePost } from '@/app/actions';

// day20 と同じく prompt でキーを聞く。消せたら、Server Action の応答に新しい一覧が入ってきて画面が入れ替わる
export default function DeleteButton({ id }) {
  const [pending, startTransition] = useTransition();
  const onClick = () => {
    const key = window.prompt('削除キーを入れてください');
    if (key === null) return;
    startTransition(async () => {
      const { ok } = await deletePost(id, key);
      if (!ok) window.alert('記事か削除キーが違います');
    });
  };
  return <button className="delete" onClick={onClick} disabled={pending}>削除</button>;
}
