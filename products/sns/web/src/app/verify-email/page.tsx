import { Suspense } from "react";
import { ConfirmEmailForm } from "~/components/forms";
import { readSession } from "~/lib/session";

// 確認のメールのリンクの行き先（day32 ステップ2）。トークンは # の後ろにあり、ブラウザの中でだけ読む
export default function VerifyEmailPage() {
  return (
    <>
      <h1>メールの確認</h1>
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><Form /></Suspense>
    </>
  );
}

async function Form() {
  const s = await readSession();
  return <ConfirmEmailForm userName={s?.userName} />;
}
