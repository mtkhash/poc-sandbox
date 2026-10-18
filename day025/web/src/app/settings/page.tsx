import { SettingsForm } from "~/components/forms";
import { requireLogin } from "~/lib/bff";

export default async function Settings() {
  const { go } = await requireLogin();
  const { data } = await go.GET("/me");
  if (!data) throw new Error("me");
  return (
    <>
      <h1>設定</h1>
      <SettingsForm me={data} />
    </>
  );
}
