"use server";

// Server Actions。ブラウザからは Next.js の POST として届き、ここから Go を呼ぶ。
// Next.js は Server Action の POST の Origin と Host を比べ、違えば断る（別のサイトからのフォーム送信を止める。ステップ3で確かめる）
import { refresh } from "next/cache";
import { redirect } from "next/navigation";
import { goClient } from "~/lib/api/client";
import { requireLogin, toFormState, type FormState } from "~/lib/bff";
import { endSession, startSession } from "~/lib/session";

const str = (f: FormData, k: string) => String(f.get(k) ?? "");

// ---- 登録・ログイン ----

export async function login(_: FormState, f: FormData): Promise<FormState> {
  const name = str(f, "name");
  const { data, error } = await goClient().POST("/tokens", { body: { name, password: str(f, "password") } });
  if (!data) return toFormState(error);
  await startSession(name, data);
  redirect("/");
}

export async function register(_: FormState, f: FormData): Promise<FormState> {
  const body = { name: str(f, "name"), password: str(f, "password"), displayName: str(f, "displayName") };
  const created = await goClient().POST("/users", { body });
  if (!created.data) return toFormState(created.error);
  const { data, error } = await goClient().POST("/tokens", { body: { name: body.name, password: body.password } });
  if (!data) return toFormState(error);
  await startSession(body.name, data);
  redirect("/");
}

export async function logout() {
  await endSession();
  redirect("/login");
}

// ---- 投稿・いいね ----

export async function createPost(_: FormState, f: FormData): Promise<FormState> {
  const { go } = await requireLogin();
  const { data, error } = await go.POST("/posts", { body: { body: str(f, "body") } });
  if (!data) return toFormState(error);
  refresh(); // 作り置きはまだないので、今のページを描き直すだけ（ステップ5で作り置きの消し方に替える）
  return { ok: true };
}

// bind で渡した値（postId など）はブラウザを通って戻ってくるので、書き換えられうる。見えるか・持ち主かは Go が確かめる
export async function setLike(postId: string, on: boolean) {
  const { go } = await requireLogin();
  const params = { path: { postId } };
  await (on ? go.PUT("/posts/{postId}/like", { params }) : go.DELETE("/posts/{postId}/like", { params }));
  refresh();
}

export async function deletePost(postId: string) {
  const { go } = await requireLogin();
  await go.DELETE("/posts/{postId}", { params: { path: { postId } } });
  refresh();
}

// ---- フォロー ----

export async function setFollow(name: string, on: boolean) {
  const { go } = await requireLogin();
  const params = { path: { name } };
  await (on ? go.PUT("/users/{name}/follow", { params }) : go.DELETE("/users/{name}/follow", { params }));
  refresh();
}

export async function answerRequest(name: string, approve: boolean) {
  const { go } = await requireLogin();
  const params = { path: { name } };
  await (approve
    ? go.POST("/me/follow-requests/{name}", { params })
    : go.DELETE("/me/follow-requests/{name}", { params }));
  refresh();
}

export async function updateMe(_: FormState, f: FormData): Promise<FormState> {
  const { go } = await requireLogin();
  const { data, error } = await go.PATCH("/me", {
    body: { displayName: str(f, "displayName"), bio: str(f, "bio"), isPrivate: f.get("isPrivate") === "on" },
  });
  if (!data) return toFormState(error);
  refresh();
  return { ok: true, message: "保存しました" };
}
