import "server-only";
import { createHash, randomBytes } from "node:crypto";

// Google でのログイン（day29）。BFF は OAuth の「クライアント」で、ブラウザを Google へ送り、戻ってきた認可コードを ID トークンに替える。
// クライアントの秘密の値はここ（BFF）だけが持つ。ID トークンの署名と中身を確かめるのは Go（BFF を信じない）

export const ISSUER = process.env.OIDC_ISSUER ?? "https://accounts.google.com";
export const CLIENT_ID = process.env.GOOGLE_CLIENT_ID ?? "";
const CLIENT_SECRET = process.env.GOOGLE_CLIENT_SECRET ?? "";
// Google に登録した戻り先と、1文字も違わない値でなければならない
export const REDIRECT_URI = process.env.GOOGLE_REDIRECT_URI ?? "http://localhost:8100/auth/google/callback";

// ログインの途中の値（state・nonce・verifier）を預ける Cookie
export const FLOW_COOKIE = "oidc";
// 初めての Google のアカウントで、名前を選ぶまでの間 ID トークンを預ける Cookie（ステップ3）。登録の画面のパスでだけ送る
export const SIGNUP_COOKIE = "oidc-signup";
export const SIGNUP_PATH = "/register/google";
// Google で確かめられたが、2 段階認証のコードが要る人の切符を預ける Cookie（day38 ステップ6）。コードを入れる画面のパスでだけ送る
export const MFA_COOKIE = "mfa-ticket";
export const MFA_PATH = "/login/mfa";
export type Signup = { idToken: string; nonce: string };

export const enabled = () => CLIENT_ID !== "" && CLIENT_SECRET !== "";

type Discovery = { issuer: string; authorization_endpoint: string; token_endpoint: string };

// ディスカバリー（/.well-known/openid-configuration）。エンドポイントの場所を書き込まずに、IdP から教わる
let discovery: Promise<Discovery> | null = null;
function discover(): Promise<Discovery> {
  discovery ??= fetch(`${ISSUER}/.well-known/openid-configuration`, { cache: "no-store" })
    .then(async (r) => {
      if (!r.ok) throw new Error(`discovery: ${r.status}`);
      const d = (await r.json()) as Discovery;
      if (d.issuer !== ISSUER) throw new Error(`discovery の issuer が ${d.issuer}`);
      return d;
    })
    .catch((e) => {
      discovery = null; // 失敗は覚えない（次で取り直す）
      throw e;
    });
  return discovery;
}

const random = () => randomBytes(32).toString("base64url");

// Flow は、ログインを始めてから戻ってくるまでの間、ブラウザの Cookie に預けておく値（暗号化する）
// mode: login = ログイン（初めてなら登録へ）、link = ログインしている人に Google をつなぐ（ステップ3）
export type Flow = { state: string; nonce: string; verifier: string; mode: "login" | "link"; createdAt: number };

// authorizationUrl は、Google のログイン画面の URL を作る。
//   state     … 戻ってきた時に、このブラウザが始めたログインかを照らす（CSRF。他人の認可コードで、攻撃者のアカウントにログインさせられるのを防ぐ）
//   nonce     … ID トークンに入って返る。Go が照らし、別の時に発行された ID トークンの差し込み・使い回しを防ぐ
//   PKCE      … verifier のハッシュ（challenge）だけを先に渡し、コードの交換の時に verifier を出す。途中で認可コードだけを盗まれても交換できない
export async function authorizationUrl(mode: Flow["mode"]): Promise<{ url: string; flow: Flow }> {
  const d = await discover();
  const flow: Flow = { state: random(), nonce: random(), verifier: random(), mode, createdAt: Date.now() };
  const challenge = createHash("sha256").update(flow.verifier).digest("base64url");
  const u = new URL(d.authorization_endpoint);
  u.search = new URLSearchParams({
    client_id: CLIENT_ID,
    redirect_uri: REDIRECT_URI,
    response_type: "code",
    scope: "openid email profile",
    state: flow.state,
    nonce: flow.nonce,
    code_challenge: challenge,
    code_challenge_method: "S256",
    prompt: "select_account",
  }).toString();
  return { url: u.toString(), flow };
}

// exchangeCode は、認可コードを ID トークンに替える（サーバーどうしの通信。ブラウザを通らない）
// 実験用（day29 ステップ4）。LAB_PKCE=wrong で別の verifier を、omit で verifier なしで交換し、Google が PKCE を確かめるかを見る
const LAB_PKCE = process.env.LAB_PKCE ?? "";

export async function exchangeCode(code: string, verifier: string): Promise<string> {
  const d = await discover();
  if (LAB_PKCE === "wrong") verifier = randomBytes(32).toString("base64url");
  const r = await fetch(d.token_endpoint, {
    method: "POST",
    headers: { "content-type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({
      grant_type: "authorization_code",
      code,
      redirect_uri: REDIRECT_URI,
      client_id: CLIENT_ID,
      client_secret: CLIENT_SECRET,
      ...(LAB_PKCE === "omit" ? {} : { code_verifier: verifier }),
    }),
    cache: "no-store",
  });
  const j = (await r.json().catch(() => ({}))) as { id_token?: string; error?: string; error_description?: string };
  if (!r.ok || !j.id_token) throw new Error(`token: ${r.status} ${j.error ?? ""} ${j.error_description ?? ""}`);
  // access_token（Google の API を呼ぶ許可証）も返るが、使わないので捨てる。持たなければ漏れない
  return j.id_token;
}

// suggestedName は、名前を選ぶ画面の表示名の候補。署名は確かめていない（確かめるのは Go）ので、入力欄の初期値にだけ使う
export function suggestedName(idToken: string): string {
  try {
    const payload = JSON.parse(Buffer.from(idToken.split(".")[1] ?? "", "base64url").toString()) as { name?: unknown };
    return typeof payload.name === "string" ? payload.name.slice(0, 50) : "";
  } catch {
    return "";
  }
}
