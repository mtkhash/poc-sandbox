import { createCipheriv, createDecipheriv, createHash, randomBytes } from "node:crypto";
import type { Session } from "./session-shared";

// Cookie に入れる方式（BFF_SESSION_STORE=cookie）のための暗号化。AES-256-GCM で、中身を読めなくし、書き換えを見つける。
// proxy.ts からも使うので "server-only" を付けない（proxy も サーバーでだけ動く）
const key = createHash("sha256").update(process.env.SESSION_SECRET ?? "local-only-session-secret-day25").digest();

type Sealed = { u: string; a: string; ax: number; r: string };

export function seal(s: Session): string {
  const iv = randomBytes(12);
  const c = createCipheriv("aes-256-gcm", key, iv);
  const body: Sealed = { u: s.userName, a: s.accessToken, ax: s.accessExpiresAt.getTime(), r: s.refreshToken };
  const enc = Buffer.concat([c.update(JSON.stringify(body)), c.final()]);
  return Buffer.concat([iv, c.getAuthTag(), enc]).toString("base64url");
}

export function unseal(v: string): Session | null {
  try {
    const b = Buffer.from(v, "base64url");
    const d = createDecipheriv("aes-256-gcm", key, b.subarray(0, 12));
    d.setAuthTag(b.subarray(12, 28));
    const j = JSON.parse(Buffer.concat([d.update(b.subarray(28)), d.final()]).toString()) as Sealed;
    return { userName: j.u, accessToken: j.a, accessExpiresAt: new Date(j.ax), refreshToken: j.r };
  } catch {
    return null; // 書き換えられた・別の鍵で作られた
  }
}
