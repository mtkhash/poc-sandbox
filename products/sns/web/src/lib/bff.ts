import "server-only";
import { redirect } from "next/navigation";
import { goClient } from "./api/client";
import { readSession, renewAfter401, type Session } from "./session";

export { toFormState, type FormState } from "./errors";

// api は、ログインしていればその人のトークンで、していなければトークンなしで Go を呼ぶクライアント
export async function api() {
  const s = await readSession();
  return { session: s, go: s ? authedClient(s) : goClient() };
}

// requireLogin は、ログインが要るページ・操作で使う。していなければログインの画面へ
export async function requireLogin() {
  const s = await readSession();
  if (!s) redirect("/login");
  return { session: s, go: authedClient(s) };
}

// authedClient は、Go が 401 を返したら（署名の鍵の入れ替え・期限の手前で無効になった、など）、一度だけ更新して呼び直す。
// BFF が更新するのは「期限が近い時」だけで、期限内に無効になったトークンでは、まだ使えるリフレッシュトークンを持っていても
// 画面ごと失敗した（ステップ6）。更新できなければ（ログアウト済み・使い回し）ログインの画面へ
function authedClient(s: Session) {
  let token = s.accessToken;
  const copies = new WeakMap<Request, Request>();
  const go = goClient(token);
  go.use({
    onRequest({ request }) {
      request.headers.set("Authorization", `Bearer ${token}`);
      copies.set(request, request.clone()); // 呼び直す時のために本文ごと写しておく（一度読んだ本文は読み直せない）
      return request;
    },
    async onResponse({ request, response }) {
      if (response.status !== 401) return undefined;
      const next = await renewAfter401(s, token);
      if (!next) redirect("/login");
      token = next.accessToken;
      const retry = copies.get(request)!;
      retry.headers.set("Authorization", `Bearer ${token}`);
      return fetch(retry);
    },
  });
  return go;
}
