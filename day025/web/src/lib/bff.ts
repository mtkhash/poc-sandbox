import "server-only";
import { redirect } from "next/navigation";
import { goClient, type Problem } from "./api/client";
import { readSession } from "./session";

// api は、ログインしていればその人のトークンで、していなければトークンなしで Go を呼ぶクライアント
export async function api() {
  const s = await readSession();
  return { session: s, go: goClient(s?.accessToken) };
}

// requireLogin は、ログインが要るページ・操作で使う。していなければログインの画面へ
export async function requireLogin() {
  const s = await readSession();
  if (!s) redirect("/login");
  return { session: s, go: goClient(s.accessToken) };
}

// フォームに返す結果。Go の Problem Details を、画面に出す文とフィールドごとの理由に直す
export type FormState = { message?: string; fields?: Record<string, string>; ok?: boolean };

export function toFormState(p: Problem | undefined): FormState {
  if (!p) return { message: "うまくいきませんでした。時間をおいてもう一度試してください" };
  const fields: Record<string, string> = {};
  for (const e of p.errors ?? []) fields[e.field] = e.message;
  return { message: p.detail ?? p.title, fields };
}
