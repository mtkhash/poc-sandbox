import { Suspense } from "react";
import { revokeApiKey, unlinkGoogle } from "~/app/actions";
import { ApiKeyForm, ChangeEmailForm, DeleteAccountForm, PasskeyManager, SettingsForm, TotpForm } from "~/components/forms";
import { requireLogin } from "~/lib/bff";

export default function Settings({ searchParams }: { searchParams: Promise<{ google?: string }> }) {
  return (
    <>
      <h1>設定</h1>
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><Form /></Suspense>
      <h2>メール</h2>
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><Email /></Suspense>
      <ChangeEmailForm />
      <h2>2 段階認証</h2>
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><Totp /></Suspense>
      <h2>パスキー</h2>
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><Passkeys /></Suspense>
      <h2>Google アカウント</h2>
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><Identities searchParams={searchParams} /></Suspense>
      <h2>API キー</h2>
      <p className="muted">自分のスクリプトなどから、あなたとして API を呼ぶためのキー。漏れたらすぐ取り消してください。</p>
      <ApiKeyForm />
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><ApiKeys /></Suspense>
      <h2>退会</h2>
      <DeleteAccountForm />
    </>
  );
}

async function Form() {
  const { go } = await requireLogin();
  const { data } = await go.GET("/me");
  if (!data) throw new Error("me");
  return <SettingsForm me={data} />;
}

// 送れない理由（day95 ステップ4）。SES の bounce（Permanent）と苦情の知らせで、Go が止めた宛先
const why = { bounce: "存在しないアドレスとして返ってきました", complaint: "迷惑メールとして報告されました" } as const;

// メール（day32 ステップ3）。確認待ちも見せる（打ち間違えたまま気づかない、を減らす）。送れない宛先は、そう言う（day95 ステップ4）
async function Email() {
  const { go } = await requireLogin();
  const { data } = await go.GET("/me/email");
  if (!data) throw new Error("me/email");
  return (
    <div className="card">
      <p>確かめたメール: {data.email ?? "なし（パスワードを忘れると、リセットできません）"}</p>
      {data.emailUndeliverable && <p className="error">{data.email} には送れません（{why[data.emailUndeliverable]}）。リセットのメールも届かないので、下で別のメールに変えてください</p>}
      {data.pending && !data.pendingUndeliverable && <p className="muted">確認待ち: {data.pending}（届いたリンクを開いて確かめてください。届かなければ、打ち間違いかもしれません）</p>}
      {data.pending && data.pendingUndeliverable && <p className="error">確認待ち: {data.pending} には送れません（{why[data.pendingUndeliverable]}）。確認のメールは届かないので、下で別のメールに変えてください</p>}
    </div>
  );
}

// 2 段階認証（day38）。TOTP_KEY のない Go では 404 なので、その時は出さない
async function Totp() {
  const { go } = await requireLogin();
  const { data } = await go.GET("/me/totp");
  if (!data) return <p className="muted">このサーバーでは使えません</p>;
  return <TotpForm enabled={data.enabled} left={data.recoveryCodesLeft} />;
}

// パスキー（day38 ステップ5）。WEBAUTHN_* のない Go では 404 なので、その時は出さない
async function Passkeys() {
  const { go } = await requireLogin();
  const { data } = await go.GET("/me/passkeys");
  if (!data) return <p className="muted">このサーバーでは使えません</p>;
  return <PasskeyManager passkeys={data.passkeys} />;
}

// つなぐ・外すの結果（day29 ステップ3）。戻り先の Route Handler から ?google= で届く
const GOOGLE_RESULT: Record<string, [string, string]> = {
  linked: ["ok", "Google のアカウントをつなぎました"],
  unlinked: ["ok", "Google のアカウントを外しました"],
  conflict: ["error", "つなげませんでした。この Google のアカウントは別の利用者にひも付いているか、別の Google のアカウントがもうつながっています"],
  last: ["error", "パスワードがないので、外すとログインできなくなります"],
  denied: ["error", "Google でのログインを取りやめました"],
  state: ["error", "途中の情報が見つかりません。もう一度やり直してください"],
  failed: ["error", "つなげませんでした。もう一度やり直してください"],
};

async function Identities({ searchParams }: { searchParams: Promise<{ google?: string }> }) {
  const { go } = await requireLogin();
  const [{ data }, { google }] = await Promise.all([go.GET("/me/identities"), searchParams]);
  if (!data) throw new Error("identities");
  const result = google ? GOOGLE_RESULT[google] : undefined;
  const linked = data.identities.find((i) => i.provider === "google");
  return (
    <div className="card">
      {result && <p className={result[0]}>{result[1]}</p>}
      {linked ? (
        <>
          <p>つないでいます: {linked.email ?? "（メールなし）"}（{at(linked.createdAt)}）</p>
          {data.hasPassword ? (
            <form action={unlinkGoogle}><button className="link">外す</button></form>
          ) : (
            <p className="muted">パスワードがないので外せません（外すとログインできなくなります）</p>
          )}
        </>
      ) : (
        <>
          <p className="muted">つなぐと、Google でもログインできます。メールが同じでも、自動ではつながりません。</p>
          {/* Route Handler へのふつうの移動（Link にすると先読みされる） */}
          <a className="button" href="/auth/google?mode=link">Google をつなぐ</a>
        </>
      )}
    </div>
  );
}

const at = (t: string | null) => (t ? new Date(t).toLocaleString("ja-JP", { timeZone: "Asia/Tokyo" }) : "—");

// 一覧には、キーそのものはない（Go も持っていない）。先頭の数文字で見分ける
async function ApiKeys() {
  const { go } = await requireLogin();
  const { data } = await go.GET("/me/api-keys");
  if (!data) throw new Error("api-keys");
  if (data.length === 0) return <p className="muted">まだありません</p>;
  return (
    <ul className="posts">
      {data.map((k) => (
        <li key={k.id} className="post">
          <div className="post-head">
            <strong>{k.name}</strong>
            <code>{k.prefix}…</code>
          </div>
          <div className="muted">範囲: {k.scopes.join(", ")}・発行: {at(k.createdAt)}・最後に使った: {at(k.lastUsedAt)}</div>
          {k.revokedAt ? (
            <div className="muted">取り消し済み（{at(k.revokedAt)}）</div>
          ) : (
            <form action={revokeApiKey.bind(null, k.id)}><button className="link">取り消す</button></form>
          )}
        </li>
      ))}
    </ul>
  );
}
