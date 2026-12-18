import { Suspense } from "react";
import { redirect } from "next/navigation";
import { decideOAuth, type OAuthParams } from "~/app/actions";
import { requireLogin } from "~/lib/bff";

// OAuth の同意の画面（day68 ステップ2）。SNS が Google の役（認可サーバー）になり、MCP のクライアントに「この人の代わりに読む」許しを出す。
// 誰か（Cookie）を知っているのは BFF なので画面はここ。確かめ（client_id の文書・redirect_uri・PKCE・resource・scope）と code を作るのは Go。
// 同意は覚えず、毎回聞く。未ログインなら proxy がログインへ回し、ログインの後にここへ戻す
export default function Authorize({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  return (
    <>
      <h1>アプリに許可しますか</h1>
      <Suspense fallback={<p className="muted">確かめています…</p>}><Consent searchParams={searchParams} /></Suspense>
    </>
  );
}

const SCOPE_LABEL = { read: "読む（タイムライン・投稿・プロフィール・フォローの申請）", write: "書く（投稿・削除・いいね・フォロー・承認・プロフィールの変更）" } as const;

async function Consent({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const q = await searchParams;
  const one = (k: string) => (typeof q[k] === "string" ? (q[k] as string) : undefined);
  const params: OAuthParams = {
    clientId: one("client_id"), redirectUri: one("redirect_uri"), responseType: one("response_type"), codeChallenge: one("code_challenge"),
    codeChallengeMethod: one("code_challenge_method"), resource: one("resource"), scope: one("scope"), state: one("state"),
  };
  const { go } = await requireLogin();
  const r = await go.POST("/oauth/requests", { body: params });
  if (!r.data) {
    // client_id・redirect_uri が確かめられない。戻り先が信用できないので、戻さずにここで止める
    return <p className="error">このアプリには許可を出せません: {r.error?.errors?.[0]?.message ?? r.error?.detail ?? "確かめられませんでした"}</p>;
  }
  if (r.data.errorRedirect) redirect(r.data.errorRedirect);
  const c = r.data;
  return (
    <div className="card">
      <p><b>{c.clientName}</b> が、あなたの代わりに SNS を使おうとしています。</p>
      <p className="muted">アプリの ID: <code>{c.clientId}</code></p>
      <p className="muted">トークンの宛先: <code>{c.resource}</code></p>
      <p className="muted">許可の後に戻る先: <code>{c.redirectUri}</code></p>
      <ul>{c.scopes.map((s) => <li key={s}>{SCOPE_LABEL[s]}</li>)}</ul>
      <form action={decideOAuth.bind(null, params)} className="row">
        <button name="decision" value="approve">許可する</button>
        <button name="decision" value="deny" className="link">拒否する</button>
      </form>
    </div>
  );
}
