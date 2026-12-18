import { timingSafeEqual } from "node:crypto";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { goClient } from "~/lib/api/client";
import { afterLogin, requireLogin } from "~/lib/bff";
import { exchangeCode, FLOW_COOKIE, MFA_COOKIE, MFA_PATH, SIGNUP_COOKIE, SIGNUP_PATH, type Flow } from "~/lib/oidc";
import { sealValue, unsealValue } from "~/lib/seal";
import { startSession } from "~/lib/session";

// Google からの戻り先（day29）。?code&state で戻ってくる
export async function GET(req: Request) {
  const q = new URL(req.url).searchParams;
  const jar = await cookies();
  const raw = jar.get(FLOW_COOKIE)?.value;
  jar.delete({ name: FLOW_COOKIE, path: "/auth/google" }); // 1回きり。同じ state で2回は戻れない
  const flow = raw ? unsealValue<Flow>("oidc", raw) : null;
  const fail = flow?.mode === "link" ? "/settings?google=" : "/login?error=google-";

  // state を照らす。このブラウザが始めたログインでなければ（攻撃者が自分の認可コードの URL を踏ませた）、ここで止める
  const state = q.get("state") ?? "";
  if (!flow || !same(state, flow.state)) {
    console.warn("google callback: state mismatch", { hasFlow: !!flow });
    redirect(`${fail}state`);
  }
  if (q.get("error")) redirect(`${fail}${q.get("error") === "access_denied" ? "denied" : "failed"}`);
  const code = q.get("code");
  if (!code) redirect(`${fail}failed`);

  let idToken: string;
  try {
    idToken = await exchangeCode(code, flow.verifier);
  } catch (e) {
    console.error("google callback: exchange", e);
    redirect(`${fail}failed`);
  }
  // 確かめるのは Go。BFF は nonce（ログインの始めに作った値）を添えて渡すだけ
  const body = { idToken, nonce: flow.nonce };

  if (flow.mode === "link") {
    // つなぐのは、今ログインしている本人。ログインが切れていればログインの画面へ
    const { go } = await requireLogin();
    const r = await go.PUT("/me/identities/google", { body });
    if (r.response.status !== 204) console.warn("google link: go", r.response.status, r.error);
    redirect(`/settings?google=${r.response.status === 204 ? "linked" : r.response.status === 409 ? "conflict" : "failed"}`);
  }

  const r = await goClient().POST("/tokens/google", { body });
  if (r.response.status === 404) {
    // 初めての Google のアカウント。名前を選ぶ画面へ。ID トークンは暗号化して10分だけ預け、登録の時に Go がもう一度確かめる
    jar.set(SIGNUP_COOKIE, sealValue("oidc-signup", body), { httpOnly: true, secure: true, sameSite: "lax", path: SIGNUP_PATH, maxAge: 600 });
    redirect(SIGNUP_PATH);
  }
  if (!r.data) {
    console.warn("google callback: go", r.response.status, r.error);
    redirect(`${fail}failed`);
  }
  if (!("accessToken" in r.data)) {
    // 2 段階認証を有効にした人。Google の確かめだけでは入れず、コードを聞く。切符は暗号化して 5 分だけ預ける
    jar.set(MFA_COOKIE, sealValue("mfa", r.data.mfaToken), { httpOnly: true, secure: true, sameSite: "lax", path: MFA_PATH, maxAge: 300 });
    redirect(MFA_PATH);
  }
  const me = await goClient(r.data.accessToken).GET("/me");
  if (!me.data) redirect(`${fail}failed`);
  await startSession(me.data.name, r.data);
  redirect(await afterLogin()); // 同意の画面から来た人は、そこへ戻す（day68 ステップ2）
}

function same(a: string, b: string) {
  const x = Buffer.from(a), y = Buffer.from(b);
  return x.length === y.length && timingSafeEqual(x, y);
}
