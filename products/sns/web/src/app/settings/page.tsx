import { Suspense } from "react";
import { SettingsForm } from "~/components/forms";
import { requireLogin } from "~/lib/bff";

export default function Settings() {
  return (
    <>
      <h1>設定</h1>
      <Suspense fallback={<p className="muted">読み込んでいます…</p>}><Form /></Suspense>
    </>
  );
}

async function Form() {
  const { go } = await requireLogin();
  const { data } = await go.GET("/me");
  if (!data) throw new Error("me");
  return <SettingsForm me={data} />;
}
