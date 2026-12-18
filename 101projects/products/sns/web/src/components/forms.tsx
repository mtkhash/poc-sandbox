"use client";

// フォームは Client Component（useActionState で、Server Action が返したエラーを入力のそばに出す）
import { startTransition, useActionState, useEffect, useId, useRef, useState } from "react";
import { changeEmail, completeUpload, confirmEmail, confirmReset, confirmTotp, createApiKey, createPost, deleteAccount, deletePasskey, disableTotp, login, loginMfa, passkeyBegin, passkeyFinish, passkeyLoginBegin, passkeyLoginFinish, register, registerWithGoogle, requestReset, startTotp, startUpload, updateMe } from "~/app/actions";
import type { FormState } from "~/lib/errors";
import type { Schemas } from "~/lib/api/client";

// エラーの文は aria-describedby で入力に結び付け、aria-invalid を付ける（day85 ステップ4）。入力に移ると、名前の後に読まれる
// エラーの文は label の外に置く。中に置くと名前にも入り、説明と合わせて2回読まれる
// 名前の欄は、iPhone の Safari が頭の 1 文字を大文字にし、自動修正もかける（day88 ステップ2。アプリのログインで mobilesim が Mobilesim になった）
const NAME_INPUT = { autoCapitalize: "none", autoCorrect: "off", spellCheck: false } as const;

function Field({ label, name, state, ...rest }: { label: string; name: string; state: FormState } & React.InputHTMLAttributes<HTMLInputElement>) {
  const id = useId();
  const msg = state.fields?.[name];
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <input id={id} name={name} aria-invalid={msg ? true : undefined} aria-describedby={msg ? `${id}-err` : undefined} {...rest} />
      {msg && <small className="error" id={`${id}-err`}>{msg}</small>}
    </div>
  );
}

// 送信中のボタン（day85 ステップ5）。disabled にするとフォーカスが body に落ちるので、aria-disabled で「無効」と伝え、
// 二重の送信は form の onSubmit で止める（guardSubmit）。aria-disabled は押せてしまうので、止めを忘れると送れる
function SubmitButton({ pending, children }: { pending: boolean; children: React.ReactNode }) {
  return <button aria-disabled={pending || undefined}>{children}</button>;
}
function guardSubmit(busy: boolean) {
  return (e: React.FormEvent<HTMLFormElement>) => {
    if (busy) e.preventDefault();
  };
}

export function AuthForm({ mode }: { mode: "login" | "register" }) {
  const [state, action, pending] = useActionState(mode === "login" ? login : register, {});
  if (state.mfa) return <MfaForm token={state.mfa} />;
  return (
    <form action={action} onSubmit={guardSubmit(pending)} className="card">
      <Field label="名前（@の後ろ）" name="name" state={state} required autoComplete="username" {...NAME_INPUT} />
      {mode === "register" && <Field label="表示名" name="displayName" state={state} required />}
      {mode === "register" && <Field label="メール（任意。確認のメールを送ります。確かめた後、パスワードを忘れた時のリセットに使う）" name="email" type="email" state={state} autoComplete="email" />}
      {/* 登録は15文字から、文字の種類の決まりはない（day31 ステップ3。NIST SP 800-63B-4）。長い1文のような言葉でよい */}
      <Field label={mode === "login" ? "パスワード" : "パスワード（15文字以上。記号や数字は要りません）"} name="password" type="password" state={state} required
        autoComplete={mode === "login" ? "current-password" : "new-password"} />
      {/* 常に置いた role="alert" に文字を入れる（day85 ステップ5）。中の文字が変わると、フォーカスを動かさずに読ませる */}
      <p className="error" role="alert">{state.message}</p>
      <SubmitButton pending={pending}>{mode === "login" ? "ログイン" : "登録する"}</SubmitButton>
    </form>
  );
}

// パスワードの後の 2 段目（day38）。違った時は、Server Action が切符を返し直すので、同じ画面で入れ直せる
export function MfaForm({ token }: { token: string }) {
  const [state, action, pending] = useActionState(loginMfa, { mfa: token });
  return (
    <form action={action} className="card">
      <input type="hidden" name="mfaToken" value={state.mfa ?? token} />
      <p>パスワードは合っています。認証アプリの 6 桁のコードを入れてください。アプリが使えない時は、回復コード（<code>xxxxx-xxxxx</code>）を入れます。</p>
      <Field label="コード" name="code" state={state} required autoComplete="one-time-code" inputMode="text" autoFocus />
      {state.message && <p className="error">{state.message}</p>}
      <button disabled={pending}>ログイン</button>
      <p className="muted"><a href="/login">パスワードからやり直す</a></p>
    </form>
  );
}

// 2 段階認証の設定（day38）。有効にする: パスワード → 秘密と QR → 認証アプリのコード → 回復コード（この時だけ表示）。外す: パスワードとコード
export function TotpForm({ enabled, left }: { enabled: boolean; left: number }) {
  const [start, startAction, startPending] = useActionState(startTotp, {});
  const [confirm, confirmAction, confirmPending] = useActionState(confirmTotp, {});
  const [off, offAction, offPending] = useActionState(disableTotp, {});
  if (confirm.recoveryCodes) {
    return (
      <div className="card">
        <p className="ok">2 段階認証を有効にしました。次のログインから、パスワードの後にコードを聞きます。</p>
        <p>回復コード（認証アプリが使えなくなった時の 1 回きりのコード）。<strong>この画面でしか見せません</strong>。紙などに写してください。</p>
        <pre>{confirm.recoveryCodes.join("\n")}</pre>
      </div>
    );
  }
  if (enabled && !off.ok) {
    return (
      <form action={offAction} className="card">
        <p>有効です（残りの回復コード: {left} 個）。</p>
        <Field label="パスワード" name="password" type="password" state={off} required autoComplete="current-password" />
        <Field label="コード（6 桁、または回復コード）" name="code" state={off} required autoComplete="one-time-code" />
        {off.message && <p className="error">{off.message}</p>}
        <button disabled={offPending}>2 段階認証を外す</button>
      </form>
    );
  }
  if (off.ok) return <p className="card ok">{off.message}</p>;
  const setup = confirm.totp ?? start.totp;
  if (!setup) {
    return (
      <form action={startAction} className="card">
        <p className="muted">パスワードの後に、認証アプリ（Google Authenticator・1Password など）の 6 桁のコードも聞くようにします。</p>
        <Field label="今のパスワード" name="password" type="password" state={start} required autoComplete="current-password" />
        {start.message && <p className="error">{start.message}</p>}
        <button disabled={startPending}>はじめる</button>
      </form>
    );
  }
  return (
    <form action={confirmAction} className="card">
      <p>認証アプリでこの QR コードを読み、出てきた 6 桁のコードを入れてください。</p>
      <div dangerouslySetInnerHTML={{ __html: setup.qr }} />
      <p className="muted">読めない時は、この秘密を手で入れます: <code>{setup.secret}</code></p>
      <Field label="コード（6 桁）" name="code" state={confirm} required autoComplete="one-time-code" inputMode="numeric" />
      {confirm.message && <p className="error">{confirm.message}</p>}
      <button disabled={confirmPending}>有効にする</button>
    </form>
  );
}

// パスキーでログイン（day38 ステップ5）。ユーザー名もパスワードも聞かない。端末が、持っている資格情報から選ばせ、指紋や PIN で本人確認をして署名する
export function PasskeyLogin() {
  const [message, setMessage] = useState("");
  const [pending, setPending] = useState(false);
  async function go() {
    setMessage("");
    setPending(true);
    try {
      const b = await passkeyLoginBegin();
      if (!("begin" in b)) return setMessage(b.message);
      const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(b.begin.options as unknown as PublicKeyCredentialRequestOptionsJSON);
      const cred = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential | null;
      if (!cred) return;
      const r = await passkeyLoginFinish(b.begin.challengeId, cred.toJSON() as unknown as Record<string, unknown>);
      if (r.message) setMessage(r.message);
    } catch (e) {
      // 取りやめ（NotAllowedError）も、ここに来る
      setMessage(e instanceof DOMException && e.name === "NotAllowedError" ? "パスキーでのログインを取りやめました" : "パスキーでログインできませんでした");
    } finally {
      setPending(false);
    }
  }
  return (
    <p>
      <button type="button" onClick={go} disabled={pending}>パスキーでログイン</button>
      {message && <span className="error"> {message}</span>}
    </p>
  );
}

// パスキーの一覧・追加・削除（day38 ステップ5）。追加も削除も、パスワードでもう一度確かめる
export function PasskeyManager({ passkeys }: { passkeys: Schemas["Passkey"][] }) {
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null);
  const [pending, setPending] = useState(false);
  const at = (t: string | null) => (t ? new Date(t).toLocaleString("ja-JP", { timeZone: "Asia/Tokyo" }) : "まだ使っていません");
  async function add(f: FormData) {
    setMessage(null);
    setPending(true);
    try {
      const b = await passkeyBegin(String(f.get("password")));
      if (!("begin" in b)) return setMessage({ ok: false, text: b.message });
      const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(b.begin.options as unknown as PublicKeyCredentialCreationOptionsJSON);
      const cred = (await navigator.credentials.create({ publicKey })) as PublicKeyCredential | null;
      if (!cred) return;
      const r = await passkeyFinish(b.begin.challengeId, String(f.get("name")), cred.toJSON() as unknown as Record<string, unknown>);
      setMessage({ ok: !!r.ok, text: r.message ?? r.fields?.credential ?? "登録できませんでした" });
    } catch (e) {
      setMessage({ ok: false, text: e instanceof DOMException && e.name === "NotAllowedError" ? "取りやめました" : "登録できませんでした" });
    } finally {
      setPending(false);
    }
  }
  async function remove(id: string, f: FormData) {
    const r = await deletePasskey(id, String(f.get("password")));
    setMessage({ ok: !!r.ok, text: r.message ?? "消せませんでした" });
  }
  return (
    <div className="card">
      {passkeys.length === 0 ? <p className="muted">まだありません</p> : (
        <ul className="posts">
          {passkeys.map((k) => (
            <li key={k.id} className="post">
              <div className="post-head"><strong>{k.name}</strong></div>
              <div className="muted">登録: {at(k.createdAt)}・最後に使った: {at(k.lastUsedAt)}</div>
              <form action={remove.bind(null, k.id)} className="inline">
                <input type="password" name="password" placeholder="パスワード" required autoComplete="current-password" />
                <button className="link">消す</button>
              </form>
            </li>
          ))}
        </ul>
      )}
      <form action={add} className="card">
        <p className="muted">この端末（指紋・顔・PIN・セキュリティキー）をパスキーとして登録すると、パスワードなしでログインできます。</p>
        <label className="field"><span>名前（見分けるため）</span><input name="name" required maxLength={50} defaultValue="この端末" /></label>
        <label className="field"><span>今のパスワード</span><input name="password" type="password" required autoComplete="current-password" /></label>
        <button disabled={pending}>パスキーを登録する</button>
      </form>
      {message && <p className={message.ok ? "ok" : "error"}>{message.text}</p>}
    </div>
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
          <Field label="名前（@の後ろ）" name="name" state={state} required autoComplete="username" {...NAME_INPUT} />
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
      <Field label="名前（@の後ろ）" name="name" state={state} required autoComplete="username" {...NAME_INPUT} />
      <Field label="表示名" name="displayName" state={state} required defaultValue={displayName} />
      {state.message && <p className="error">{state.message}</p>}
      <button disabled={pending}>登録する</button>
    </form>
  );
}

// putImage は、1枚を置いて確かめ、画像の id を返す（day55 ステップ6）。
// ①BFF に署名を頼む → ②ブラウザがストレージへ直に PUT（CORS）→ ③BFF から Go に確かめさせる（書き直し・EXIF を落とす）
async function putImage(file: File): Promise<string> {
  const t = await startUpload(file.type, file.size);
  if ("error" in t) throw new Error(t.error);
  const res = await fetch(t.url, { method: "PUT", headers: t.headers, body: file });
  if (!res.ok) throw new Error(`画像を置けませんでした（${res.status}）`);
  const c = await completeUpload(t.id);
  if ("error" in c) throw new Error(c.error);
  return t.id;
}

// 下書き（day81 ステップ4）。本文と鍵を localStorage に置き、送れたら消す。開き直しても、切れて画面が変わっても戻せる
const DRAFT = "sns:draft:post";
type Draft = { body: string; key: string };
const readDraft = (): Draft | null => { try { return JSON.parse(localStorage.getItem(DRAFT) ?? "null"); } catch { return null; } };
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));
const waitOnline = () => new Promise<void>((r) => (navigator.onLine ? r() : addEventListener("online", () => r(), { once: true })));
const RETRY = [1000, 2000, 4000]; // 送り直しの間（3回まで）

export function PostForm({ idemKey }: { idemKey: string }) {
  const [key, setKey] = useState(idemKey);
  const [note, setNote] = useState(""); // 送り直し・つながっていない、の知らせ
  const [offline, setOffline] = useState(false);
  const draft = useRef<Draft>({ body: "", key: idemKey });
  // 通信が切れた時（fetch の TypeError）は、Server Action の reject を error.tsx まで上げず、同じ鍵で送り直す。
  // 鍵が同じなので、届いていたのに返事だけ切れた時も、Go が1回目の投稿を返す（2つにならない）
  async function send(prev: FormState, f: FormData): Promise<FormState> {
    for (let i = 0; ; i++) {
      // 圏外の知らせは pending と offline から描く。最初の await の前の setState は action の遷移の中で、終わるまで画面に出ないため
      if (!navigator.onLine) await waitOnline();
      try {
        const r = await createPost(prev, f);
        setNote("");
        return r;
      } catch (e) {
        if (!(e instanceof TypeError)) throw e;
        if (i >= RETRY.length) {
          setNote("");
          return { message: "送れたか分かりません。下書きは残っています。もう一度押すと、同じ投稿として送ります（2つにはなりません）" };
        }
        setNote(`つながりにくいので、送り直しています（${i + 1}/${RETRY.length}）`);
        await sleep(RETRY[i] ?? 4000);
      }
    }
  }
  const [state, action, pending] = useActionState(send, {});
  const ids = useId();
  const [uploading, setUploading] = useState("");
  const [error, setError] = useState("");
  const [done, setDone] = useState(false); // 「投稿しました」（day85 ステップ5）
  const ref = useRef<HTMLFormElement>(null);
  const area = () => ref.current?.elements.namedItem("body") as HTMLTextAreaElement | null;
  const save = (body: string) => {
    draft.current = { body, key: draft.current.key };
    if (body) localStorage.setItem(DRAFT, JSON.stringify(draft.current));
    else localStorage.removeItem(DRAFT);
  };
  // 開いた時: 残っている下書きがあれば、本文と鍵を戻す（鍵も戻すので、送れていたかもしれない下書きを送り直しても1つ）
  useEffect(() => {
    const saved = readDraft();
    const a = area();
    if (saved?.body && a && !a.value) {
      a.value = saved.body;
      draft.current = saved;
      setKey(saved.key);
    } else {
      draft.current = { body: a?.value ?? "", key };
    }
    const on = () => setOffline(!navigator.onLine);
    on();
    addEventListener("online", on);
    addEventListener("offline", on);
    return () => { removeEventListener("online", on); removeEventListener("offline", on); };
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (state.ok) {
      // 送れた: 下書きを消し、次の下書きの鍵にする
      const next = crypto.randomUUID();
      draft.current = { body: "", key: next };
      localStorage.removeItem(DRAFT);
      setKey(next);
      setDone(true);
      ref.current?.reset();
    } else {
      // 送れなかった: React は action の後に form を空に戻すので、下書きから戻す
      const a = area();
      if (a && !a.value && draft.current.body) a.value = draft.current.body;
    }
  }, [state]);
  async function submit(f: FormData) {
    // ファイルはフォームから外す（Server Action に本体を送らない）。代わりに、置き終えた画像の id を足す
    const files = f.getAll("files").filter((x): x is File => x instanceof File && x.size > 0);
    f.delete("files");
    setError("");
    setDone(false);
    try {
      for (const [i, file] of files.entries()) {
        setUploading(`画像を置いています（${i + 1}/${files.length}）`);
        f.append("mediaId", await putImage(file));
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      return;
    } finally {
      setUploading("");
    }
    startTransition(() => action(f)); // await の後は、フォームの action の遷移から外れるので、包み直す
  }
  return (
    <form action={submit} onSubmit={guardSubmit(pending || !!uploading)} ref={ref} className="card">
      <input type="hidden" name="idempotencyKey" value={key} />
      {/* ブラウザでの確かめは親切（文字数を超えて打てない）。守りは Go（空白だけ・文字数） */}
      {/* placeholder だけだと書き始めると消えるので、見えるラベルにする（day85 ステップ4） */}
      <div className="field">
        <label htmlFor={`${ids}-b`}>いまどうしてる？</label>
        <textarea id={`${ids}-b`} name="body" rows={3} required maxLength={280} onInput={(e) => save(e.currentTarget.value)}
          aria-invalid={state.fields?.body ? true : undefined} aria-describedby={state.fields?.body ? `${ids}-body` : undefined} />
        {state.fields?.body && <small className="error" id={`${ids}-body`}>{state.fields.body}</small>}
      </div>
      {/* accept は選ぶ画面の絞り込みだけ。中身の種類は Go がマジックバイトで確かめる */}
      <div className="field">
        <label htmlFor={`${ids}-f`}>画像（JPEG・PNG・WebP。任意）</label>
        <input id={`${ids}-f`} type="file" name="files" accept="image/jpeg,image/png,image/webp" multiple
          aria-invalid={state.fields?.mediaIds ? true : undefined} aria-describedby={state.fields?.mediaIds ? `${ids}-media` : undefined} />
        {state.fields?.mediaIds && <small className="error" id={`${ids}-media`}>{state.fields.mediaIds}</small>}
      </div>
      {/* 知らせの入れ物は常に置き、文字だけを変える（day85 ステップ5）。失敗は alert（割り込む）、途中と成功は status（今の読み上げの後）。
          display: none にするとツリーから消えるので、空でも消さない */}
      <div className="live">
        <p className="error" role="alert">{error || (state.message && !state.ok ? state.message : "")}</p>
        <p className="muted" role="status">
          {uploading || note || (offline ? (pending ? "つながっていません。つながったら送ります（下書きは残っています）" : "つながっていません。書いた文は、この端末に残します") : "") || (done ? "投稿しました" : "")}
        </p>
      </div>
      <SubmitButton pending={pending || !!uploading}>投稿する</SubmitButton>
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

// タイムラインの要約（day28）。1回に数秒かかり料金も出るので、ボタンを押した時だけ呼ぶ（表示のたびには呼ばない）。
// できた所から出す（day67 ステップ2）: BFF の /api/summary が Go の SSE を写し、ここで event: delta をつなげる
export function SummaryForm() {
  const [text, setText] = useState("");
  const [sources, setSources] = useState<number | null>(null);
  const [message, setMessage] = useState("");
  const [pending, setPending] = useState(false);
  async function ask(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const question = String(new FormData(e.currentTarget).get("question") ?? "");
    setText("");
    setSources(null);
    setMessage("");
    setPending(true);
    try {
      const r = await fetch("/api/summary", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ question }) });
      if (r.status === 401) return setMessage("ログインし直してください");
      if (!r.ok || !r.body) {
        const p = await r.json().catch(() => null);
        return setMessage(p?.detail ?? "いま要約できません");
      }
      // SSE の件は空行で区切られる。塊は件の途中で切れるので、空行までを溜めてから読む
      const reader = r.body.pipeThrough(new TextDecoderStream()).getReader();
      let buf = "";
      for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        buf += value;
        let i;
        while ((i = buf.indexOf("\n\n")) >= 0) {
          const block = buf.slice(0, i);
          buf = buf.slice(i + 2);
          const event = /^event: (.*)$/m.exec(block)?.[1];
          const data = /^data: (.*)$/m.exec(block)?.[1];
          if (!event || !data) continue; // : started などの注釈
          const d = JSON.parse(data);
          if (event === "delta") setText((t) => t + d.text);
          if (event === "done") {
            setText(d.summary);
            setSources(d.postIds.length);
          }
          if (event === "error") {
            setText("");
            setMessage(d.detail);
          }
        }
      }
    } catch {
      setMessage("つながりが切れました。やり直してください");
    } finally {
      setPending(false);
    }
  }
  return (
    <form onSubmit={ask} className="card">
      <label className="field">
        <span>タイムラインについて AI に聞く（空なら最近の要約）</span>
        <input name="question" maxLength={200} />
      </label>
      {message && <p className="error">{message}</p>}
      {text && (
        <p className="summary">
          {text} {sources !== null && <small className="muted">（元にした投稿 {sources} 件）</small>}
        </p>
      )}
      <button disabled={pending}>{pending ? (text ? "書いています…" : "考えています…") : "AI に聞く"}</button>
    </form>
  );
}

// 退会（day60 ステップ2）。パスワードで確かめ直す。受け付けたらログインの画面へ
export function DeleteAccountForm() {
  const [state, action, pending] = useActionState(deleteAccount, {});
  return (
    <form action={action} className="card">
      <p className="muted">投稿・画像・いいね・フォローを消し、ログインできなくします。取り消せません。</p>
      <Field label="パスワード" name="password" type="password" state={state} required autoComplete="current-password" />
      {state.message && <p className="error">{state.message}</p>}
      <button disabled={pending}>退会する</button>
    </form>
  );
}
