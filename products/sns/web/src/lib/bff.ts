import "server-only";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";
import { goClient } from "./api/client";
import { goFetch } from "./api/go-fetch";
import { readSession, renewAfter401, type Session } from "./session";
import { COOKIE_OPTIONS } from "./session-shared";

export { toFormState, type FormState } from "./errors";

// clientIPHeaders は、利用者の IP を Go に伝えるヘッダー（day31 ステップ2）。Go はログインの試行を IP ごとに数えるが、
// Go から見た接続の相手は BFF なので、ここで伝える。X-Forwarded-For の最後（いちばん近い中継が付けた値）を使う。
// Next.js は X-Forwarded-For が届かなかった時だけ接続の相手の IP を入れるので、利用者が付けて送った値は残る。前に置く中継が上書きする前提
export async function clientIPHeaders(): Promise<Record<string, string>> {
  const ip = (await headers()).get("x-forwarded-for")?.split(",").at(-1)?.trim() ?? "";
  return { "X-Client-IP": ip, "X-Proxy-Secret": process.env.PROXY_SECRET ?? "" };
}

// 端末の印（day31 ステップ2）。Go がログインに成功した時に返す。次のログインで渡すと、名前ごとの試行の上限で止められない
// （他人がわざと間違えて締め出しても、前に成功したこのブラウザからは入れる）。ログアウトしても消さない（端末についての印なので）
const DEVICE_COOKIE = "device";

export async function deviceToken() {
  return (await cookies()).get(DEVICE_COOKIE)?.value;
}

export async function rememberDevice(token: string | undefined) {
  if (token) (await cookies()).set(DEVICE_COOKIE, token, { ...COOKIE_OPTIONS, maxAge: 90 * 24 * 60 * 60 });
}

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
      return goFetch(retry); // 呼び直しにも BFF の証明を付ける（day76 ステップ5）
    },
  });
  return go;
}

// ---- OAuth の同意の画面へ戻す（day68 ステップ2） ----
// 未ログインで /oauth/authorize に来た人は、proxy が戻り先を Cookie に預けてログインへ回す。ログインの後はそこへ戻す。
// 戻すのは /oauth/authorize? で始まる時だけ（任意の URL に戻すと、ログインの画面が開いたリダイレクトの踏み台になる）
export const OAUTH_RETURN_COOKIE = "oauth_return";

export async function afterLogin(): Promise<string> {
  const jar = await cookies();
  const v = jar.get(OAUTH_RETURN_COOKIE)?.value;
  if (!v) return "/";
  jar.delete(OAUTH_RETURN_COOKIE);
  return v.startsWith("/oauth/authorize?") ? v : "/";
}
