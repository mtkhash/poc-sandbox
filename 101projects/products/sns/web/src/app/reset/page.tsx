import { ResetRequestForm } from "~/components/forms";

// パスワードのリセットを頼む（day31 ステップ4）
export default function ResetPage() {
  return (
    <>
      <h1>パスワードのリセット</h1>
      <ResetRequestForm />
    </>
  );
}
