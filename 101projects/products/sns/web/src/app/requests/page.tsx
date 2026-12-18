import Link from "next/link";
import { Suspense } from "react";
import { answerRequest } from "~/app/actions";
import { requireLogin } from "~/lib/bff";

export default function Requests() {
  return (
    <>
      <h1>承認待ちのフォロー</h1>
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><List /></Suspense>
    </>
  );
}

async function List() {
  const { go } = await requireLogin();
  const { data } = await go.GET("/me/follow-requests");
  if (!data?.length) return <p className="muted">ありません</p>;
  return (
    <ul className="posts">
      {data.map((u) => (
        <li key={u.name} className="post row">
          <Link href={`/u/${u.name}`}><b>{u.displayName}</b> <span className="muted">@{u.name}</span></Link>
          <span className="row">
            <form action={answerRequest.bind(null, u.name, true)}><button>承認</button></form>
            <form action={answerRequest.bind(null, u.name, false)}><button className="link">断る</button></form>
          </span>
        </li>
      ))}
    </ul>
  );
}
