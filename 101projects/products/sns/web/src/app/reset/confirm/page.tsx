import { ResetConfirmForm } from "~/components/forms";

// メールのリンクの行き先（day31 ステップ4）。トークンは # の後ろにあり、ブラウザの中でだけ読む
export default function ResetConfirmPage() {
  return (
    <>
      <h1>新しいパスワード</h1>
      <ResetConfirmForm />
    </>
  );
}
