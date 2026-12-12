"use server";

// Server Actions。ブラウザからは Next.js の POST として届き、ここから Go を呼ぶ。
// Next.js は Server Action の POST の Origin と Host を比べ、違えば断る（別のサイトからのフォーム送信を止める。ステップ3で確かめる）
import { refresh, updateTag } from "next/cache";
import { cookies } from "next/headers";
import { redirect, unstable_rethrow } from "next/navigation";
import QRCode from "qrcode";
import { goClient, type Schemas } from "~/lib/api/client";
import { afterLogin, clientIPHeaders, deviceToken, rememberDevice, requireLogin, toFormState, type FormState } from "~/lib/bff";
import { UNAVAILABLE } from "~/lib/errors";
import { MFA_COOKIE, MFA_PATH, SIGNUP_COOKIE, SIGNUP_PATH, type Signup } from "~/lib/oidc";
import { unsealValue } from "~/lib/seal";
import { endSession, replaceSession, startSession } from "~/lib/session";

const str = (f: FormData, k: string) => String(f.get(k) ?? "");

// guard は、Go につながらない（fetch failed）などの例外を、フォームの文にする。そのままだと Server Action の例外が
// ページのエラーの画面まで上がる。redirect などの Next.js の合図（例外の形をしている）は、unstable_rethrow でそのまま通す
async function guard(fn: () => Promise<FormState>): Promise<FormState> {
  try {
    return await fn();
  } catch (e) {
    unstable_rethrow(e);
    console.error("server action", e);
    return { message: UNAVAILABLE };
  }
}

// 書き込みの後に、作り置き（lib/public.ts）の札を消す。updateTag は Server Action の中だけで使え、
// 次の表示で作り直しを待つので、書いた本人に古い画面を見せない。Go からの知らせ（/api/revalidate）でも消えるが、
// それは書き込みの応答の後に届きうるので、本人の画面のためにここでも消す
const touch = (...tags: string[]) => {
  for (const t of tags) updateTag(t);
  refresh();
};

// ---- 登録・ログイン ----

// passwordLogin は、名前とパスワードで Go にログインし、BFF のセッションを始める。だめなら画面に出す文を返す（login・confirmEmail で使う）
// 2 段階認証を有効にした人は、パスワードが合っても 202 で切符が返り、トークンはまだない（day38）。その時は { mfa: 切符 }
async function passwordLogin(f: FormData): Promise<{ error: FormState } | { pair: Schemas["TokenPair"] } | { mfa: string }> {
  const name = str(f, "name");
  const r = await goClient().POST("/tokens", {
    body: { name, password: str(f, "password"), deviceToken: await deviceToken() },
    headers: await clientIPHeaders(),
  });
  if (!r.data) return { error: toFormState(r) };
  if (!("accessToken" in r.data)) return { mfa: r.data.mfaToken };
  await rememberDevice(r.data.deviceToken);
  await startSession(name, r.data);
  return { pair: r.data };
}

export async function login(_: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    const r = await passwordLogin(f);
    if ("error" in r) return r.error;
    if ("mfa" in r) return { mfa: r.mfa };
    redirect(await afterLogin()); // 同意の画面から来た人は、そこへ戻す（day68 ステップ2）
  });
}

// 2 段目（day38）。切符とコード（認証アプリの 6 桁、または回復コード）で、Go からトークンを受け取り、BFF のセッションを始める。
// 違った時は切符を返し直して、同じ画面でもう一度入れられるようにする（切符は期限内なら使える。回数は Go が切符の持ち主ごとに数える）
export async function loginMfa(_: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    const mfa = str(f, "mfaToken");
    const r = await goClient().POST("/tokens/mfa", { body: { mfaToken: mfa, code: str(f, "code") }, headers: await clientIPHeaders() });
    if (!r.data) {
      if (r.response.status === 401 || r.response.status === 429) return { mfa, message: r.error?.detail ?? "コードが違います" };
      return { mfa, ...toFormState(r) };
    }
    // 名前は、受け取ったトークンで Go に聞く（画面から来た値は信じない）
    const me = await goClient(r.data.accessToken).GET("/me");
    if (!me.data) return { message: UNAVAILABLE };
    await rememberDevice(r.data.deviceToken);
    await startSession(me.data.name, r.data);
    (await cookies()).delete({ name: MFA_COOKIE, path: MFA_PATH }); // Google から来た時に預けた切符
    redirect(await afterLogin());
  });
}

// 2 段階認証の設定（day38）。有効にする前にパスワードで確かめ、Go が秘密を作る。QR は秘密を読むだけの画像なので、ここで SVG にする
export async function startTotp(_: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    const { go } = await requireLogin();
    const r = await go.POST("/me/totp", { body: { password: str(f, "password") }, headers: await clientIPHeaders() });
    if (!r.data) return toFormState(r);
    const qr = await QRCode.toString(r.data.otpauthUrl, { type: "svg", margin: 1, width: 200 });
    return { totp: { secret: r.data.secret, qr } };
  });
}

export async function confirmTotp(prev: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    const { session, go } = await requireLogin();
    const r = await go.POST("/me/totp/confirm", { body: { code: str(f, "code") }, headers: await clientIPHeaders() });
    // 間違えても、秘密の画面は残す（同じ秘密でもう一度入れられるように）
    if (!r.data) return { totp: prev.totp, ...toFormState(r) };
    // 有効にすると、Go はほかの端末と一緒にこの画面の組も止める。返ってきた新しい組に書き直す（day60 ステップ6）
    await replaceSession(session, r.data.session);
    return { ok: true, recoveryCodes: r.data.recoveryCodes };
  });
}

export async function disableTotp(_: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    const { go } = await requireLogin();
    const r = await go.POST("/me/totp/disable", { body: { password: str(f, "password"), code: str(f, "code") }, headers: await clientIPHeaders() });
    if (r.response.status !== 204) return toFormState(r);
    refresh();
    return { ok: true, message: "2 段階認証を外しました" };
  });
}

// メールの確認（day32 ステップ2）。Go は、リンクを送った利用者としてログインしている時だけ通す。
// ログインしていなければ、同じフォームで名前とパスワードを受け取り、ログインしてから確かめる
export async function confirmEmail(_: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    let go;
    if (f.get("name")) {
      const r = await passwordLogin(f);
      if ("error" in r) return r.error;
      if ("mfa" in r) return { message: "2 段階認証を有効にした人は、先に通常のログインをしてから、このリンクを開いてください" };
      go = goClient(r.pair.accessToken);
    } else {
      go = (await requireLogin()).go;
    }
    const r = await go.POST("/email-verifications/confirm", { body: { token: str(f, "token") } });
    if (r.response.status !== 204) return toFormState(r);
    return { ok: true, message: "メールを確かめました。パスワードを忘れた時は、このメールにリセットのリンクを送ります" };
  });
}

export async function register(_: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    const body = { name: str(f, "name"), password: str(f, "password"), displayName: str(f, "displayName"), email: str(f, "email") || undefined };
    const created = await goClient().POST("/users", { body });
    if (!created.data) return toFormState(created);
    const r = await goClient().POST("/tokens", { body: { name: body.name, password: body.password }, headers: await clientIPHeaders() });
    if (!r.data) return toFormState(r);
    if (!("accessToken" in r.data)) redirect("/login"); // 登録したばかりの人に 2 段目はない（型のため）
    await rememberDevice(r.data.deviceToken);
    await startSession(body.name, r.data);
    redirect("/");
  });
}

// パスワードのリセット（day31 ステップ4）。Go はいてもいなくても 202 を返すので、ここも同じ言葉を出す
export async function requestReset(_: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    const r = await goClient().POST("/password-resets", { body: { email: str(f, "email") }, headers: await clientIPHeaders() });
    if (r.response.status !== 202) return toFormState(r);
    return { ok: true, message: "そのメールで登録した人がいれば、リセットのリンクを送りました。30分以内に開いてください" };
  });
}

export async function confirmReset(_: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    const r = await goClient().POST("/password-resets/confirm", { body: { token: str(f, "token"), password: str(f, "password") } });
    if (r.response.status !== 204) return toFormState(r);
    return { ok: true, message: "パスワードを替えました。ほかの端末のログインは止めました。新しいパスワードでログインしてください" };
  });
}

// メールを変える（day32 ステップ3）。Go がパスワードでもう一度確かめ、新しいメールに確認のリンクを送る
export async function changeEmail(_: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    const { go } = await requireLogin();
    const r = await go.POST("/me/email", { body: { email: str(f, "email"), password: str(f, "password") }, headers: await clientIPHeaders() });
    if (r.response.status !== 202) return toFormState(r);
    refresh();
    return { ok: true, message: "新しいメールに確認のリンクを送りました。開いて確かめるまでは、今のメールのままです" };
  });
}

// Google で登録する（day29 ステップ3）。ID トークンは、戻り先で預けた Cookie から。Go がもう一度確かめる
export async function registerWithGoogle(_: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    const jar = await cookies();
    const raw = jar.get(SIGNUP_COOKIE)?.value;
    const s = raw ? unsealValue<Signup>("oidc-signup", raw) : null;
    if (!s) return { message: "登録の途中の情報が見つかりません。もう一度 Google でログインしてください" };
    const name = str(f, "name");
    const r = await goClient().POST("/users/google", { body: { ...s, name, displayName: str(f, "displayName") } });
    if (r.response.status === 401) return { message: "時間がたちすぎました。もう一度 Google でログインしてください" };
    if (!r.data) return toFormState(r);
    jar.delete({ name: SIGNUP_COOKIE, path: SIGNUP_PATH });
    await startSession(name, r.data);
    redirect("/");
  });
}

export async function unlinkGoogle() {
  const { go } = await requireLogin();
  const r = await go.DELETE("/me/identities/google");
  redirect(`/settings?google=${r.response.status === 204 ? "unlinked" : r.response.status === 409 ? "last" : "failed"}`);
}

// 退会（day60 ステップ2）。Go が 202 を返した時点で、トークンも API キーも使えない。BFF のセッションもここで消す
// （消さないと、次に開いた画面が1回だけ、BFF に残った名前で描かれた。ステップ1）
export async function deleteAccount(_: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    const { go } = await requireLogin();
    const r = await go.DELETE("/me", { body: { password: str(f, "password") }, headers: await clientIPHeaders() });
    if (r.response.status !== 202) return toFormState(r);
    await endSession();
    redirect("/login?withdrawn=1");
  });
}

export async function logout() {
  await endSession();
  redirect("/login");
}

// ---- 投稿・いいね ----

export async function createPost(_: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    const { session, go } = await requireLogin();
    // mediaId は、ブラウザが置いて complete まで済ませた画像の id（day55 ステップ6）。自分の物か・済んでいるかは Go が確かめる
    const mediaIds = f.getAll("mediaId").map(String);
    // 鍵は下書き1つに1つ（day81 ステップ4）。最初の鍵はページを描く時にサーバーが入れるので、JS の前に押して貯まった送信にも付く
    const key = str(f, "idempotencyKey");
    const r = await go.POST("/posts", {
      params: { header: key ? { "Idempotency-Key": key } : {} },
      body: { body: str(f, "body"), ...(mediaIds.length ? { mediaIds } : {}) },
    });
    if (!r.data) return toFormState(r);
    touch(`user:${session.userName}`, `posts:${session.userName}`);
    return { ok: true };
  });
}

// ---- 画像（day55 ステップ6） ----
// 画像の本体は BFF を通さない。BFF は Go に署名を頼んで送り先を返すだけで、ブラウザがストレージへ直に PUT する

export type UploadTicket = { id: string; url: string; headers: Record<string, string> } | { error: string };

export async function startUpload(contentType: string, size: number): Promise<UploadTicket> {
  const { go } = await requireLogin();
  const r = await go.POST("/uploads", { body: { contentType: contentType as Schemas["UploadCreate"]["contentType"], size } });
  if (!r.data) return { error: r.error?.detail ?? "画像を置けません" };
  return { id: r.data.id, url: r.data.put.url, headers: r.data.put.headers ?? {} };
}

export async function completeUpload(id: string): Promise<{ ok: true } | { error: string }> {
  const { go } = await requireLogin();
  const r = await go.POST("/uploads/{uploadId}/complete", { params: { path: { uploadId: id } } });
  return r.data ? { ok: true } : { error: r.error?.detail ?? "画像を確かめられません" };
}

// bind で渡した値（postId など）はブラウザを通って戻ってくるので、書き換えられうる。見えるか・持ち主かは Go が確かめる
export async function setLike(postId: string, on: boolean, author: string) {
  const { go } = await requireLogin();
  const params = { path: { postId } };
  await (on ? go.PUT("/posts/{postId}/like", { params }) : go.DELETE("/posts/{postId}/like", { params }));
  touch(`posts:${author}`);
}

export async function deletePost(postId: string) {
  const { session, go } = await requireLogin();
  await go.DELETE("/posts/{postId}", { params: { path: { postId } } });
  touch(`user:${session.userName}`, `posts:${session.userName}`);
}

// ---- フォロー ----

export async function setFollow(name: string, on: boolean) {
  const { session, go } = await requireLogin();
  const params = { path: { name } };
  await (on ? go.PUT("/users/{name}/follow", { params }) : go.DELETE("/users/{name}/follow", { params }));
  touch(`user:${name}`, `user:${session.userName}`);
}

export async function answerRequest(name: string, approve: boolean) {
  const { session, go } = await requireLogin();
  const params = { path: { name } };
  await (approve
    ? go.POST("/me/follow-requests/{name}", { params })
    : go.DELETE("/me/follow-requests/{name}", { params }));
  touch(`user:${name}`, `user:${session.userName}`);
}

export async function updateMe(_: FormState, f: FormData): Promise<FormState> {
  return guard(async () => {
    const { go } = await requireLogin();
    const r = await go.PATCH("/me", {
      body: { displayName: str(f, "displayName"), bio: str(f, "bio"), isPrivate: f.get("isPrivate") === "on" },
    });
    if (!r.data) return toFormState(r);
    // 鍵の有無は、投稿の一覧の見え方も変える。user だけを消すと、鍵をかけた後も作り置きの一覧が見えてしまう
    touch(`user:${r.data.name}`, `posts:${r.data.name}`);
    return { ok: true, message: "保存しました" };
  });
}

// ---- API キー（day27 ステップ1） ----

// キーそのものは、発行の応答で1回だけ Go から返る。BFF は保存せず、そのまま本人の画面に1回だけ出す
export type KeyState = FormState & { key?: string };

export async function createApiKey(_: KeyState, f: FormData): Promise<KeyState> {
  return guard(async () => {
    const { go } = await requireLogin();
    const scopes = (["read", "write"] as const).filter((s) => f.get(s) === "on");
    const r = await go.POST("/me/api-keys", { body: { name: str(f, "name"), scopes } });
    if (!r.data) return toFormState(r);
    refresh();
    return { ok: true, key: r.data.key, message: "発行しました。キーはこの画面を離れると二度と表示されません" };
  });
}

export async function revokeApiKey(keyId: string) {
  const { go } = await requireLogin();
  await go.DELETE("/me/api-keys/{keyId}", { params: { path: { keyId } } });
  refresh();
}

// ---- 人の確認（day67 ステップ5） ----

// 残す・隠すを Go に渡す。確かめる人かどうかは Go が見る（403 なら何もしない）。書いた人のページの作り置きは、Go が捨てさせる
export async function decideModeration(postId: string, f: FormData) {
  const { go } = await requireLogin();
  const action = str(f, "action") === "hide" ? "hide" : "keep";
  const note = str(f, "note").trim();
  await go.POST("/moderation/posts/{postId}", { params: { path: { postId } }, body: note ? { action, note } : { action } });
  refresh(); // 待ち行列を描き直す（作り置きしないページ）
}

// ---- パスキー（day38 ステップ5） ----
// ブラウザの navigator.credentials は Client Component が呼ぶ。ここは、その前後の Go とのやり取り。
// 資格情報（credential）は PublicKeyCredential.toJSON() の結果をそのまま Go に渡す（Go が署名・オリジン・チャレンジを確かめる）

type Begin = { begin: { challengeId: string; options: Record<string, unknown> } } | { message: string };

export async function passkeyBegin(password: string): Promise<Begin> {
  try {
    const { go } = await requireLogin();
    const r = await go.POST("/me/passkeys/begin", { body: { password }, headers: await clientIPHeaders() });
    return r.data ? { begin: r.data } : { message: toFormState(r).message ?? UNAVAILABLE };
  } catch (e) {
    unstable_rethrow(e);
    return { message: UNAVAILABLE };
  }
}

export async function passkeyFinish(challengeId: string, name: string, credential: Record<string, unknown>): Promise<FormState> {
  return guard(async () => {
    const { go } = await requireLogin();
    const r = await go.POST("/me/passkeys/finish", { body: { challengeId, name, credential } });
    if (!r.data) return toFormState(r);
    refresh();
    return { ok: true, message: `「${r.data.name}」を登録しました` };
  });
}

export async function deletePasskey(id: string, password: string): Promise<FormState> {
  return guard(async () => {
    const { go } = await requireLogin();
    const r = await go.POST("/me/passkeys/{id}/delete", { params: { path: { id } }, body: { password }, headers: await clientIPHeaders() });
    if (r.response.status !== 204) return toFormState(r);
    refresh();
    return { ok: true, message: "消しました" };
  });
}

export async function passkeyLoginBegin(): Promise<Begin> {
  try {
    const r = await goClient().POST("/passkeys/login/begin", { headers: await clientIPHeaders() });
    return r.data ? { begin: r.data } : { message: toFormState(r).message ?? UNAVAILABLE };
  } catch (e) {
    unstable_rethrow(e);
    return { message: UNAVAILABLE };
  }
}

// 署名が正しければ、パスワードも 2 段目も聞かずにセッションを始める。失敗の理由は Go が分けて言わない
export async function passkeyLoginFinish(challengeId: string, credential: Record<string, unknown>): Promise<FormState> {
  return guard(async () => {
    const r = await goClient().POST("/passkeys/login/finish", { body: { challengeId, credential }, headers: await clientIPHeaders() });
    if (!r.data) return r.response.status === 401 ? { message: r.error?.detail ?? "パスキーでログインできませんでした" } : toFormState(r);
    const me = await goClient(r.data.accessToken).GET("/me");
    if (!me.data) return { message: UNAVAILABLE };
    await rememberDevice(r.data.deviceToken);
    await startSession(me.data.name, r.data);
    redirect(await afterLogin());
  });
}

// ---- OAuth の同意（day68 ステップ2） ----

export type OAuthParams = Schemas["OAuthAuthorizeRequest"];

// 許可・拒否を Go に渡し、戻り先（クライアントの redirect_uri に code か error）へ送る。頼みは Go がもう一度確かめる。
// Server Action は fetch で届き、外の URL への redirect はブラウザの location の書き換えになる（CSP の form-action 'self' に当たらない）
export async function decideOAuth(params: OAuthParams, f: FormData) {
  const { go } = await requireLogin();
  const r = await go.POST("/oauth/grants", { body: { ...params, approve: str(f, "decision") === "approve" } });
  if (!r.data) redirect("/oauth/authorize/error");
  redirect(r.data.redirect);
}
