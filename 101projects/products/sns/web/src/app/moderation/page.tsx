import { Suspense } from "react";
import { decideModeration } from "~/app/actions";
import { requireLogin } from "~/lib/bff";

// 人の確認（day67 ステップ5）。誰が確かめてよいかは Go が決める（moderators の表）。ここは並べて、残す・隠すを渡すだけ。
// 鍵アカウントの投稿も出るので、ナビには出さない（URL を知っている確かめる人だけが開く）
export default function Moderation() {
  return (
    <>
      <h1>確認待ちの投稿</h1>
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><Queue /></Suspense>
    </>
  );
}

const label = { review: "AI: 要確認", unchecked: "AI: 判定できず", block: "AI: 載せた後に block（隠し中）" } as const;

async function Queue() {
  const { go } = await requireLogin();
  const { data, response } = await go.GET("/moderation/queue");
  if (response.status === 403) return <p className="error">確かめる人だけが開けます</p>;
  if (!data?.length) return <p className="muted">ありません</p>;
  return (
    <ul className="posts">
      {data.map((it) => (
        <li key={it.postId} className="post" data-post={it.postId}>
          <p className="muted">
            @{it.author} ・ {label[it.verdict]}{it.categories.length > 0 && `（${it.categories.join("・")}）`}
            {it.verdict === "unchecked" && ` ・ ${it.attempts} 回試した`}
          </p>
          <p>{it.body}</p>
          {it.reason && <p className="muted">理由: {it.reason}</p>}
          <form action={decideModeration.bind(null, it.postId)} className="row">
            <input name="note" maxLength={500} placeholder="決めた理由（記録に残る）" />
            <button name="action" value="keep" style={{ whiteSpace: "nowrap" }}>{it.hidden ? "戻す" : "残す"}</button>
            <button name="action" value="hide" className="link" style={{ whiteSpace: "nowrap" }}>隠す</button>
          </form>
        </li>
      ))}
    </ul>
  );
}
