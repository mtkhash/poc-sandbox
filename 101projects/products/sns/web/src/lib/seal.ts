import { createCipheriv, createDecipheriv, createHash, randomBytes } from "node:crypto";
import type { Session } from "./session-shared";

// AES-256-GCM の暗号化。中身を読めなくし、書き換えを見つける。aad（追加データ）は暗号化しないが、
// 復号の時に同じ値を渡さないと失敗する（暗号文を別の文脈へ写しても使えないようにひも付ける）。
// proxy.ts からも使うので "server-only" を付けない（proxy もサーバーでだけ動く）
export function encrypt(key: Buffer, plain: string, aad?: Buffer): Buffer {
  const iv = randomBytes(12);
  const c = createCipheriv("aes-256-gcm", key, iv);
  if (aad) c.setAAD(aad);
  const enc = Buffer.concat([c.update(plain, "utf8"), c.final()]);
  return Buffer.concat([iv, c.getAuthTag(), enc]); // 12バイトの IV ＋ 16バイトの認証タグ ＋ 本体
}

// decrypt は、鍵・aad が違う・書き換えられた時に例外を投げる
// authTagLength を書かないと、Node 24 は 4 バイトに切ったタグでも通す（28 バイト未満の値で起きる）。16 に固定する（day30 ステップ4。Semgrep の gcm-no-tag-length）
export function decrypt(key: Buffer, b: Buffer, aad?: Buffer): string {
  const d = createDecipheriv("aes-256-gcm", key, b.subarray(0, 12), { authTagLength: 16 });
  d.setAuthTag(b.subarray(12, 28));
  if (aad) d.setAAD(aad);
  return Buffer.concat([d.update(b.subarray(28)), d.final()]).toString("utf8");
}

// ---- Cookie に入れる方式（BFF_SESSION_STORE=cookie）----

const cookieKey = createHash("sha256").update(process.env.SESSION_SECRET ?? "local-only-session-secret-sns").digest();

type Sealed = { u: string; a: string; ax: number; r: string };

export function seal(s: Session): string {
  const body: Sealed = { u: s.userName, a: s.accessToken, ax: s.accessExpiresAt.getTime(), r: s.refreshToken };
  return encrypt(cookieKey, JSON.stringify(body)).toString("base64url");
}

export function unseal(v: string): Session | null {
  try {
    const j = JSON.parse(decrypt(cookieKey, Buffer.from(v, "base64url"))) as Sealed;
    return { userName: j.u, accessToken: j.a, accessExpiresAt: new Date(j.ax), refreshToken: j.r };
  } catch {
    return null; // 書き換えられた・別の鍵で作られた
  }
}

// ---- 短い間だけ Cookie に預ける値（day29 の Google でのログインの state・nonce・PKCE の verifier）----

// purpose を aad にし、別の用途の Cookie に写しても読めないようにする
export function sealValue(purpose: string, v: unknown): string {
  return encrypt(cookieKey, JSON.stringify(v), Buffer.from(purpose)).toString("base64url");
}

export function unsealValue<T>(purpose: string, raw: string): T | null {
  try {
    return JSON.parse(decrypt(cookieKey, Buffer.from(raw, "base64url"), Buffer.from(purpose))) as T;
  } catch {
    return null;
  }
}
