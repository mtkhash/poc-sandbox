"use client";

// フォームは Client Component（useActionState で、Server Action が返したエラーを入力のそばに出す）
import { useActionState, useEffect, useRef } from "react";
import { createPost, login, register, updateMe } from "~/app/actions";
import type { FormState } from "~/lib/bff";
import type { Schemas } from "~/lib/api/client";

function Field({ label, name, state, ...rest }: { label: string; name: string; state: FormState } & React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <label className="field">
      <span>{label}</span>
      <input name={name} {...rest} />
      {state.fields?.[name] && <small className="error">{state.fields[name]}</small>}
    </label>
  );
}

export function AuthForm({ mode }: { mode: "login" | "register" }) {
  const [state, action, pending] = useActionState(mode === "login" ? login : register, {});
  return (
    <form action={action} className="card">
      <Field label="名前（@の後ろ）" name="name" state={state} required autoComplete="username" />
      {mode === "register" && <Field label="表示名" name="displayName" state={state} required />}
      <Field label="パスワード" name="password" type="password" state={state} required
        autoComplete={mode === "login" ? "current-password" : "new-password"} />
      {state.message && <p className="error">{state.message}</p>}
      <button disabled={pending}>{mode === "login" ? "ログイン" : "登録する"}</button>
    </form>
  );
}

export function PostForm() {
  const [state, action, pending] = useActionState(createPost, {});
  const ref = useRef<HTMLFormElement>(null);
  useEffect(() => { if (state.ok) ref.current?.reset(); }, [state]);
  return (
    <form action={action} ref={ref} className="card">
      <textarea name="body" rows={3} placeholder="いまどうしてる？" required />
      {state.fields?.body && <small className="error">{state.fields.body}</small>}
      {state.message && !state.ok && <p className="error">{state.message}</p>}
      <button disabled={pending}>投稿する</button>
    </form>
  );
}

export function SettingsForm({ me }: { me: Schemas["Me"] }) {
  const [state, action, pending] = useActionState(updateMe, {});
  return (
    <form action={action} className="card">
      <Field label="表示名" name="displayName" defaultValue={me.displayName} state={state} required />
      <label className="field">
        <span>自己紹介</span>
        <textarea name="bio" defaultValue={me.bio} rows={3} />
        {state.fields?.bio && <small className="error">{state.fields.bio}</small>}
      </label>
      <label className="check"><input type="checkbox" name="isPrivate" defaultChecked={me.isPrivate} /> 鍵アカウントにする</label>
      {state.message && <p className={state.ok ? "ok" : "error"}>{state.message}</p>}
      <button disabled={pending}>保存する</button>
    </form>
  );
}
