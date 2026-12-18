import "server-only";
import { cacheLife, cacheTag } from "next/cache";
import { goClient } from "./api/client";

// ログインしていない人に見せる、全員に同じ部分だけを作り置きする（ステップ5）。
// トークンを付けずに Go を呼ぶので、返るのは「誰でも見られるもの」だけ。人によって違う部分（フォローの状態・自分のいいね）はここに入れない。
// 'use cache' の中では cookies() を読めない（読もうとすると next-request-in-use-cache で止まる）ので、うっかりトークンを使う道もない
const life = { stale: 30, revalidate: 300, expire: 3600 }; // 札で消し損ねても、5分で作り直す（Go からの知らせが届かなかった時の備え）

// Go が 5xx を返した時は、値で返さず投げる（day64 ステップ4）。値で返すと失敗が作り置きに入り、db が戻った後も約5分（revalidate）エラーのままだった（day64 ステップ1）。
// 投げた分は作り置きされず、作り直しの時に投げたなら前の作り置きを出し続ける。404・403 などは、全員に同じ答えなので今までどおり値で作り置く。
// 通信の失敗（Go が落ちている）は、openapi-fetch が投げるので、もともと作り置かれない
export class PublicFetchError extends Error {
  constructor(what: string, readonly status: number) {
    super(`${what}: ${status}`);
  }
}

export async function publicProfile(name: string) {
  "use cache";
  cacheLife(life);
  cacheTag(`user:${name}`);
  const { data, response } = await goClient().GET("/users/{name}", { params: { path: { name } } });
  if (response.status >= 500) throw new PublicFetchError("profile", response.status);
  return { status: response.status, data };
}

export async function publicPosts(name: string, cursor?: string) {
  "use cache";
  cacheLife(life);
  cacheTag(`posts:${name}`);
  const { data, error, response } = await goClient().GET("/users/{name}/posts", {
    params: { path: { name }, query: { cursor, limit: 20 } },
  });
  if (response.status >= 500) throw new PublicFetchError("posts", response.status);
  return { status: response.status, data, detail: error?.detail };
}
