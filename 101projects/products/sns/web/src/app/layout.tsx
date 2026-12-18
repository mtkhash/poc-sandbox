import Link from "next/link";
import { Suspense } from "react";
import { logout } from "./actions";
import { Analytics } from "~/components/analytics";
import { Notices } from "~/components/notices";
import { SwRegister } from "~/components/sw-register";
import { readSession } from "~/lib/session";
import "./globals.css";

export const metadata = { title: "SNS" };

// Cookie を読む部分（ログインしているか）は <Suspense> の中に置く。外側（枠・ロゴ）は作り置きの殻になる
async function Nav() {
  // BFF の DB が落ちていても、枠（ロゴ）までは出す。ここで投げると、ルートのレイアウトごとエラーの画面になる。
  // 読めなかった時に「ログインしていない」のナビを出すと、ログイン中の人に紛らわしいので、ナビを空にする
  let s;
  try {
    s = await readSession();
  } catch (e) {
    console.error("nav", e);
    return <nav />;
  }
  return (
    <nav>
      {s ? (
        <>
          <Link href={`/u/${s.userName}`}>@{s.userName}</Link>
          <Link href="/requests">承認待ち</Link>
          <Link href="/settings">設定</Link>
          {/* 知らせ（day56 ステップ6）。data-logout は、ログアウトしたらほかのタブの接続も閉じる目印 */}
          <Notices me={s.userName} />
          <form action={logout} data-logout><button className="link">ログアウト</button></form>
        </>
      ) : (
        <>
          <Link href="/login">ログイン</Link>
          <Link href="/register">登録</Link>
        </>
      )}
    </nav>
  );
}

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="ja">
      <body>
        {/* 本文へ飛ぶ（day85 ステップ4）。キーボードだけの人が、毎回ナビを Tab で通らずに済む */}
        <a href="#main" className="skip">本文へ飛ぶ</a>
        <header className="top">
          <Link href="/" className="brand">SNS</Link>
          <Suspense fallback={<nav />}><Nav /></Suspense>
        </header>
        <main id="main" tabIndex={-1}>{children}</main>
        {/* GA4（day78 ステップ4）。GA_ID がなければ何も出さない */}
        <Suspense><Analytics /></Suspense>
        {/* PWA の Service Worker（day87 ステップ1） */}
        <SwRegister />
      </body>
    </html>
  );
}
