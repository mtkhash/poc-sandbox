import { cookies } from "next/headers";
import Link from "next/link";
import { Suspense } from "react";
import { GoogleSignupForm } from "~/components/forms";
import { SIGNUP_COOKIE, suggestedName, type Signup } from "~/lib/oidc";
import { unsealValue } from "~/lib/seal";

// 初めての Google のアカウントで、名前を選ぶ画面（day29 ステップ3）。
// 名前は誰でも見られるので、メールの @ の前から自動で作らない（作ると、名前からメールが分かる）
export default function GoogleSignupPage() {
  return (
    <>
      <h1>Google で登録</h1>
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><Form /></Suspense>
    </>
  );
}

async function Form() {
  const raw = (await cookies()).get(SIGNUP_COOKIE)?.value;
  const s = raw ? unsealValue<Signup>("oidc-signup", raw) : null;
  if (!s) return <p>登録の途中の情報が見つかりません。<Link href="/login">ログインの画面</Link>から、もう一度 Google でログインしてください。</p>;
  return (
    <>
      <p className="muted">この SNS での名前（@の後ろ）を決めてください。名前は誰でも見られます。メールアドレスは公開されません。</p>
      <GoogleSignupForm displayName={suggestedName(s.idToken)} />
    </>
  );
}
