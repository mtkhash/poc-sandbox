"use client";
// 投稿フォーム。送る前にサーバーと同じ zod のスキーマで確かめ、通ったら tRPC の mutation（POST /api/trpc/post.create）で送る
import { useState } from "react";
import { z } from "zod";

import { createPostInput } from "~/lib/postInput";
import { api } from "~/trpc/react";

type Errors = Partial<Record<"name" | "body" | "deleteKey" | "request", string>>;

export function PostForm() {
  const utils = api.useUtils();
  const [errors, setErrors] = useState<Errors>({});
  const create = api.post.create.useMutation({
    onSuccess: async () => {
      // 一覧の問い合わせを古いことにし、表示中のもの（最新のページ）を GET /api/trpc/post.list で読み直す
      await utils.post.list.invalidate();
    },
    onError: (err) => {
      // サーバーの zod の検証エラーは、trpc.ts の errorFormatter で項目ごとに届く（型も付く）
      const fe = err.data?.zodError?.fieldErrors;
      setErrors(fe ? first(fe) : { request: "投稿できませんでした" });
    },
  });

  return (
    <form
      // JS が動く前・切られている時は onSubmit が動かず、ブラウザが普通に送る。method がないと既定の GET になり、
      // GET /?name=…&body=…&deleteKey=… と削除キーが URL（履歴・ログ・Referer）に載った。POST なら本文に入る
      method="post"
      className="mb-6 flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        const form = e.currentTarget;
        const fd = new FormData(form);
        const values = { name: fd.get("name"), body: fd.get("body"), deleteKey: fd.get("deleteKey") };
        const parsed = createPostInput.safeParse(values);
        if (!parsed.success) return setErrors(first(z.flattenError(parsed.error).fieldErrors));
        setErrors({});
        // 送るのは変換前の値（サーバーでもう一度同じスキーマを通す）
        create.mutate(values as z.input<typeof createPostInput>, { onSuccess: () => form.reset() });
      }}
    >
      <input name="name" placeholder="名前（空なら名無しさん）" className="rounded border p-2" />
      <Err msg={errors.name} />
      <textarea name="body" placeholder="本文" className="rounded border p-2" />
      <Err msg={errors.body} />
      <input name="deleteKey" type="password" placeholder="削除キー（空なら消せない）" className="rounded border p-2" />
      <Err msg={errors.deleteKey} />
      <Err msg={errors.request} />
      <button className="rounded bg-blue-700 p-2 text-white disabled:opacity-50" disabled={create.isPending}>
        {create.isPending ? "送信中…" : "投稿する"}
      </button>
    </form>
  );
}

function first(fe: Record<string, string[] | undefined>): Errors {
  return Object.fromEntries(Object.entries(fe).map(([k, v]) => [k, v?.[0]]));
}

function Err({ msg }: { msg?: string }) {
  return msg ? <p className="text-sm text-red-700">{msg}</p> : null;
}
