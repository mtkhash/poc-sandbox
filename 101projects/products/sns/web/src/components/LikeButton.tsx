"use client";

// いいね（day81 ステップ5）。返事を待たずに useOptimistic で数を先に変え、返事（描き直したページ）が来たら本当の値に置き換える。
// 通信が切れた時は、遷移の終わりで useOptimistic が元の値に戻るので、例外を error.tsx まで上げずに、そばに一言出す。
// 付ける・外すは画面の値から決めるので、返事の前に 2 回押すと「付けて外す」になる（bind の値だと 2 回とも「付ける」だった）。
// 代わりに JS がないと押せない（hydration の前に押した分は、React が貯めて後で送る）
import { useOptimistic, useState } from "react";
import { setLike } from "~/app/actions";

export function LikeButton({ postId, author, liked, count }: { postId: string; author: string; liked: boolean; count: number }) {
  const [view, setView] = useOptimistic({ liked, count });
  const [failed, setFailed] = useState(false);
  async function toggle() {
    const on = !view.liked;
    setView({ liked: on, count: view.count + (on ? 1 : -1) });
    setFailed(false);
    try {
      await setLike(postId, on, author);
    } catch (e) {
      if (!(e instanceof TypeError)) throw e;
      setFailed(true);
    }
  }
  return (
    <form action={toggle}>
      {/* ♥ は読み上げでは記号の名前になるので隠し、見えない文字で「いいね」と言う（day85 ステップ4）。名前は「いいね 1」 */}
      <button className={view.liked ? "liked" : ""} aria-pressed={view.liked}><span aria-hidden="true">♥</span><span className="sr-only">いいね</span> {view.count}</button>
      {failed && <small className="error"> いいねできませんでした</small>}
    </form>
  );
}
