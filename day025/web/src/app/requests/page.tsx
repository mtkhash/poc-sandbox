import Link from "next/link";
import { answerRequest } from "~/app/actions";
import { requireLogin } from "~/lib/bff";

export default async function Requests() {
  const { go } = await requireLogin();
  const { data } = await go.GET("/me/follow-requests");
  return (
    <>
      <h1>承認待ちのフォロー</h1>
      {!data?.length && <p className="muted">ありません</p>}
      <ul className="posts">
        {data?.map((u) => (
          <li key={u.name} className="post row">
            <Link href={`/u/${u.name}`}><b>{u.displayName}</b> <span className="muted">@{u.name}</span></Link>
            <span className="row">
              <form action={answerRequest.bind(null, u.name, true)}><button>承認</button></form>
              <form action={answerRequest.bind(null, u.name, false)}><button className="link">断る</button></form>
            </span>
          </li>
        ))}
      </ul>
    </>
  );
}
