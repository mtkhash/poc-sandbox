"use client";

// フォームは Client Component（useActionState で、Server Action が返したエラーを入力のそばに出す）
import { useActionState, useEffect, useRef, useState } from "react";
import { changeEmail, confirmEmail, confirmReset, createApiKey, createPost, login, register, registerWithGoogle, requestReset, summarize, updateMe } from "~/app/actions";
import type { FormState } from "~/lib/errors";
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
      {mode === "register" && <Field label="メール（任意。確認のメールを送ります。確かめた後、パスワードを忘れた時のリセットに使う）" name="email" type="email" state={state} autoComplete="email" />}
      {/* 登録は15文字から、文字の種類の決まりはない（day31 ステップ3。NIST SP 800-63B-4）。長い1文のような言葉でよい */}
      <Field label={mode === "login" ? "パスワード" : "パスワード（15文字以上。記号や数字は要りません）"} name="password" type="password" state={state} required
        autoComplete={mode === "login" ? "current-password" : "new-password"} />
      {state.message && <p className="error">{state.message}</p>}
      <button disabled={pending}>{mode === "login" ? "ログイン" : "登録する"}</button>
    </form>
  );
}

// パスワードのリセットを頼む（day31 ステップ4）
export function ResetRequestForm() {
  const [state, action, pending] = useActionState(requestReset, {});
  return (
    <form action={action} className="card">
      <Field label="登録したメール" name="email" type="email" state={state} required autoComplete="email" />
      {state.message && <p className={state.ok ? "muted" : "error"}>{state.message}</p>}
      <button disabled={pending}>リセットのリンクを送る</button>
    </form>
  );
}

// メールのリンクから、新しいパスワードを決める（day31 ステップ4）。
// トークンは URL の # の後ろにあり、サーバーには届かないので、ここで読んでフォームに入れる。読んだら、アドレスバーと履歴からも消す
export function ResetConfirmForm() {
  const [state, action, pending] = useActionState(confirmReset, {});
  const [token, setToken] = useState("");
  useEffect(() => {
    const t = new URLSearchParams(location.hash.slice(1)).get("token");
    if (t) {
      setToken(t);
      history.replaceState(null, "", location.pathname);
    }
  }, []);
  if (state.ok) return <p className="card">{state.message} <a href="/login">ログイン</a></p>;
  return (
    <form action={action} className="card">
      <input type="hidden" name="token" value={token} />
      <Field label="新しいパスワード（15文字以上。記号や数字は要りません）" name="password" type="password" state={state} required autoComplete="new-password" />
      {(state.fields?.token || state.message) && <p className="error">{state.fields?.token ?? state.message}</p>}
      <button disabled={pending || !token}>パスワードを替える</button>
    </form>
  );
}

// メールの確認（day32 ステップ2）。トークンは # の後ろ。ログインしていなければ、名前とパスワードも受け取る
// （確認は、そのアカウントでログインしている人にしか通せない。リンクを開けるのは受信箱を持つ人で、アカウントの持ち主とは限らない）
export function ConfirmEmailForm({ userName }: { userName?: string }) {
  const [state, action, pending] = useActionState(confirmEmail, {});
  const [token, setToken] = useState("");
  useEffect(() => {
    const t = new URLSearchParams(location.hash.slice(1)).get("token");
    if (t) {
      setToken(t);
      history.replaceState(null, "", location.pathname);
    }
  }, []);
  if (state.ok) return <p className="card">{state.message}</p>;
  return (
    <form action={action} className="card">
      <input type="hidden" name="token" value={token} />
      {userName ? (
        <p>@{userName} のメールとして確かめます。</p>
      ) : (
        <>
          <p className="muted">メールを確かめるには、そのアカウントでログインしてください。</p>
          <Field label="名前（@の後ろ）" name="name" state={state} required autoComplete="username" />
          <Field label="パスワード" name="password" type="password" state={state} required autoComplete="current-password" />
        </>
      )}
      {(state.fields?.token || state.message) && <p className="error">{state.fields?.token ?? state.message}</p>}
      <button disabled={pending || !token}>{userName ? "確かめる" : "ログインして確かめる"}</button>
    </form>
  );
}

// メールを変える（day32 ステップ3）。パスワードも求める（盗まれたセッションだけでは、リセットの宛先を替えられないように）
export function ChangeEmailForm() {
  const [state, action, pending] = useActionState(changeEmail, {});
  return (
    <form action={action} className="card">
      <Field label="新しいメール" name="email" type="email" state={state} required autoComplete="email" />
      <Field label="今のパスワード" name="password" type="password" state={state} required autoComplete="current-password" />
      {state.message && <p className={state.ok ? "muted" : "error"}>{state.message}</p>}
      <button disabled={pending}>確認のリンクを送る</button>
    </form>
  );
}

// Google で登録する時の名前（day29 ステップ3）。表示名の初期値は Google の名前
export function GoogleSignupForm({ displayName }: { displayName: string }) {
  const [state, action, pending] = useActionState(registerWithGoogle, {});
  return (
    <form action={action} className="card">
      <Field label="名前（@の後ろ）" name="name" state={state} required autoComplete="username" />
      <Field label="表示名" name="displayName" state={state} required defaultValue={displayName} />
      {state.message && <p className="error">{state.message}</p>}
      <button disabled={pending}>登録する</button>
    </form>
  );
}

export function PostForm() {
  const [state, action, pending] = useActionState(createPost, {});
  const ref = useRef<HTMLFormElement>(null);
  useEffect(() => { if (state.ok) ref.current?.reset(); }, [state]);
  return (
    <form action={action} ref={ref} className="card">
      {/* ブラウザでの確かめは親切（文字数を超えて打てない）。守りは Go（空白だけ・文字数） */}
      <textarea name="body" rows={3} placeholder="いまどうしてる？" required maxLength={280} />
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

// API キーの発行（day27 ステップ1）。発行したキーは、この時だけ表示する
export function ApiKeyForm() {
  const [state, action, pending] = useActionState(createApiKey, {});
  return (
    <form action={action} className="card">
      <Field label="キーの名前" name="name" state={state} required maxLength={50} placeholder="例: 投稿のバックアップ" />
      <div className="check">
        <label className="check"><input type="checkbox" name="read" defaultChecked /> read（読む）</label>
        <label className="check"><input type="checkbox" name="write" /> write（投稿・いいね・フォロー）</label>
      </div>
      {state.fields?.scopes && <small className="error">{state.fields.scopes}</small>}
      {state.message && <p className={state.ok ? "ok" : "error"}>{state.message}</p>}
      {state.key && <code className="secret">{state.key}</code>}
      <button disabled={pending}>発行する</button>
    </form>
  );
}

// タイムラインの要約（day28）。1回に数秒かかり料金も出るので、ボタンを押した時だけ呼ぶ（表示のたびには呼ばない）
export function SummaryForm() {
  const [state, action, pending] = useActionState(summarize, {});
  return (
    <form action={action} className="card">
      <input name="question" maxLength={200} placeholder="タイムラインについて聞く（空なら最近の要約）" />
      {state.message && <p className="error">{state.message}</p>}
      {state.summary && <p className="summary">{state.summary} <small className="muted">（元にした投稿 {state.sources} 件）</small></p>}
      <button disabled={pending}>{pending ? "考えています…" : "AI に聞く"}</button>
    </form>
  );
}
