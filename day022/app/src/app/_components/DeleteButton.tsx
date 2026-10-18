"use client";
import { api } from "~/trpc/react";

// day21 と同じく prompt でキーを聞く。消せたら一覧を読み直す
export function DeleteButton({ id }: { id: number }) {
  const utils = api.useUtils();
  const del = api.post.delete.useMutation({
    onSuccess: async ({ ok }) => {
      if (!ok) return window.alert("記事か削除キーが違います");
      await utils.post.list.invalidate(); // 開いているページ（最新・古いページ）の一覧を全部古いことにする
    },
  });
  const onClick = () => {
    const key = window.prompt("削除キーを入れてください");
    if (key !== null) del.mutate({ id, deleteKey: key });
  };
  return (
    <button className="ml-auto text-red-700 disabled:opacity-50" onClick={onClick} disabled={del.isPending}>
      削除
    </button>
  );
}
