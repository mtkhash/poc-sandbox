import type { Problem, Schemas } from "./api/client";

// Go の Problem Details を、利用者に見せる文にする（ステップ6）。
// Go は機械が読める理由（code・limit）と開発者向けの message を返し、画面の言葉はここで決める（Go は画面を持たない。
// 別の画面〔スマホアプリなど〕が同じ API を使っても、それぞれの言葉で出せる）。
// 5xx・知らない状態コードでは、Go の detail を出さない（中身を外に漏らさない）

// mfa は、パスワードが合って 2 段目が要る時の切符（day38。パスワードが通ったことだけを言う 5 分の印で、コードがなければ使えない）。
// totp は、2 段階認証を有効にする途中の秘密と QR（SVG）、recoveryCodes は、有効にした時に 1 度だけ見せる回復コード
export type FormState = {
  message?: string;
  fields?: Record<string, string>;
  ok?: boolean;
  mfa?: string;
  totp?: { secret: string; qr: string };
  recoveryCodes?: string[];
};

export const UNAVAILABLE = "いま処理できません。時間をおいてもう一度試してください";

const LABEL: Record<string, string> = { body: "本文", name: "名前", password: "パスワード", displayName: "表示名", bio: "自己紹介", scopes: "範囲", email: "メール" };
const PATTERN: Record<string, string> = {
  body: "空白だけでは投稿できません",
  displayName: "空白だけにはできません",
  name: "英数字と _ - だけにしてください",
  email: "メールの形が正しくありません",
};

export function fieldMessage(e: Schemas["FieldError"]): string {
  const label = LABEL[e.field] ?? "入力";
  switch (e.code) {
    case "required":
      return `${label}を入れてください`;
    case "minLength":
      return e.limit === 1 ? `${label}を入れてください` : `${label}は${e.limit}文字以上にしてください`;
    case "maxLength":
      return `${label}は${e.limit}文字以内にしてください`;
    case "pattern":
      return PATTERN[e.field] ?? `${label}の形が正しくありません`;
    default:
      // リセット（day31）・確認（day32）のリンクの値。正しくない・期限切れ・使用済み（・ほかのアカウントのもの）を分けて言わない。
      // Go の message は利用者向けに書いてある
      if (e.field === "token" || e.field === "code") return e.message;
      // パスワードの72バイト（bcrypt の上限）は、Go のハンドラーが invalid で返す
      return e.field === "password" ? "パスワードが長すぎます（絵文字などは1文字を数文字分に数えます）" : `${label}を確かめてください`;
  }
}

export function toFormState(r: { error?: Problem; response?: Response }): FormState {
  const status = r.response?.status ?? 0;
  const p = r.error;
  if (status === 400) {
    const fields: Record<string, string> = {};
    for (const e of p?.errors ?? []) if (e.field && !fields[e.field]) fields[e.field] = fieldMessage(e); // 1つのフィールドに1つ
    return { message: "入力を確かめてください", fields };
  }
  if (status === 401) return { message: "名前かパスワードが違うか、ログインが切れています" };
  // 403・404・409 の detail は、Go のハンドラーが利用者向けに書いた日本語（他人の投稿は消せない、など）。
  // 422 は荒らしの判定で載せなかった時（day28）。detail は Claude が書いた理由（投稿した人に見せてよい言い方にさせている）。
  // 漏えい済みのパスワードの時（day31）も 422 で、detail は Go が利用者向けに書いた文
  if (status === 403 || status === 404 || status === 409 || status === 422) return { message: p?.detail ?? p?.title };
  // 429 はログインの試行が多すぎる時（day31）。detail に待つ秒数が入る
  if (status === 429) return { message: p?.detail ?? "試行が多すぎます。時間をおいてください" };
  return { message: UNAVAILABLE };
}
