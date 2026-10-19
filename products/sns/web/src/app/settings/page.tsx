import { Suspense } from "react";
import { revokeApiKey } from "~/app/actions";
import { ApiKeyForm, SettingsForm } from "~/components/forms";
import { requireLogin } from "~/lib/bff";

export default function Settings() {
  return (
    <>
      <h1>設定</h1>
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><Form /></Suspense>
      <h2>API キー</h2>
      <p className="muted">自分のスクリプトなどから、あなたとして API を呼ぶためのキー。漏れたらすぐ取り消してください。</p>
      <ApiKeyForm />
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><ApiKeys /></Suspense>
    </>
  );
}

async function Form() {
  const { go } = await requireLogin();
  const { data } = await go.GET("/me");
  if (!data) throw new Error("me");
  return <SettingsForm me={data} />;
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
