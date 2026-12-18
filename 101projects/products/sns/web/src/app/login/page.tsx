import Link from "next/link";
import { Suspense } from "react";
import { AuthForm, PasskeyLogin } from "~/components/forms";

// Google でのログインが失敗して戻った時の言葉（day29）。何が違ったかの詳しい中身は、BFF と Go のログにだけ残す
const GOOGLE_ERRORS: Record<string, string> = {
  "google-disabled": "Google でのログインは設定されていません",
  "google-denied": "Google でのログインを取りやめました",
  "google-state": "ログインの途中の情報が見つかりません。もう一度はじめからやり直してください",
  "google-failed": "Google でのログインに失敗しました。もう一度やり直してください",
};

async function GoogleError({ searchParams }: { searchParams: Promise<{ error?: string; withdrawn?: string }> }) {
  const { error: e, withdrawn } = await searchParams;
  // 退会を受け付けた後（day60 ステップ2）
  if (withdrawn) return <p className="ok">退会を受け付けました。投稿などは、まもなく消えます</p>;
  return e && GOOGLE_ERRORS[e] ? <p className="error">{GOOGLE_ERRORS[e]}</p> : null;
}

export default function LoginPage({ searchParams }: { searchParams: Promise<{ error?: string; withdrawn?: string }> }) {
  return (
    <>
      <h1>ログイン</h1>
      <Suspense><GoogleError searchParams={searchParams} /></Suspense>
      <AuthForm mode="login" />
      <PasskeyLogin />
      {/* Route Handler へのふつうの移動（Link にすると先読みされ、押していないのにログインが始まる） */}
      <p><a className="button" href="/auth/google">Google でログイン</a></p>
      <p className="muted"><Link href="/reset">パスワードを忘れた</Link></p>
      <p className="muted">はじめての人は <Link href="/register">登録</Link></p>
    </>
  );
}
