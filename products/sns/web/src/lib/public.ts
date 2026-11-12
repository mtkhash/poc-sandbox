import "server-only";
import { cacheLife, cacheTag } from "next/cache";
import { goClient } from "./api/client";

// ログインしていない人に見せる、全員に同じ部分だけを作り置きする（ステップ5）。
// トークンを付けずに Go を呼ぶので、返るのは「誰でも見られるもの」だけ。人によって違う部分（フォローの状態・自分のいいね）はここに入れない。
// 'use cache' の中では cookies() を読めない（読もうとすると next-request-in-use-cache で止まる）ので、うっかりトークンを使う道もない
// 札で消し損ねても、5分で作り直す（Go からの知らせが届かなかった時の備え）。
// LAB_PUBLIC_REVALIDATE は実験用（day56 ステップ5）。2台のメモリで、古いのが続く長さを短い時間で見る
const life = { stale: 30, revalidate: Number(process.env.LAB_PUBLIC_REVALIDATE) || 300, expire: 3600 };

export async function publicProfile(name: string) {
  "use cache";
  cacheLife(life);
  cacheTag(`user:${name}`);
  const { data, response } = await goClient().GET("/users/{name}", { params: { path: { name } } });
  return { status: response.status, data };
}

export async function publicPosts(name: string, cursor?: string) {
  "use cache";
  cacheLife(life);
  cacheTag(`posts:${name}`);
  const { data, error, response } = await goClient().GET("/users/{name}/posts", {
    params: { path: { name }, query: { cursor, limit: 20 } },
  });
  return { status: response.status, data, detail: error?.detail };
}
