import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { Suspense } from "react";
import { MfaForm } from "~/components/forms";
import { MFA_COOKIE } from "~/lib/oidc";
import { unsealValue } from "~/lib/seal";

// Google で確かめられた後の 2 段目（day38 ステップ6）。切符は戻り先の Route Handler が Cookie に預けたもの。
// 名前とパスワードで入った時は、この画面を通らず、ログインの画面の中でコードを聞く
export default function LoginMfaPage() {
  return (
    <>
      <h1>ログイン</h1>
      <p>Google では確かめられました。この SNS で 2 段階認証を有効にしているので、コードも入れてください。</p>
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><Form /></Suspense>
    </>
  );
}

async function Form() {
  const raw = (await cookies()).get(MFA_COOKIE)?.value;
  const ticket = raw ? unsealValue<string>("mfa", raw) : null;
  if (!ticket) redirect("/login");
  return <MfaForm token={ticket} />;
}
