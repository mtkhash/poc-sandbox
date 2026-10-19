import Link from "next/link";
import { AuthForm } from "~/components/forms";

export default function LoginPage() {
  return (
    <>
      <h1>ログイン</h1>
      <AuthForm mode="login" />
      <p className="muted">はじめての人は <Link href="/register">登録</Link></p>
    </>
  );
}
