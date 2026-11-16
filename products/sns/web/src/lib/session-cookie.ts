import "server-only";
import { cookies } from "next/headers";
import { goClient, type Schemas } from "./api/client";
import { seal, unseal } from "./seal";
import { BFF_COOKIE, COOKIE_OPTIONS, expiresAt, type Session } from "./session-shared";

// Cookie に入れる方式（BFF_SESSION_STORE=cookie）。トークンの組を暗号化して Cookie に入れ、BFF は何も保存しない。
// Server Component からは Cookie を書けないので、期限が近い時の更新は proxy.ts が描画の前に行う
export const COOKIE = BFF_COOKIE;

export async function startSession(userName: string, pair: Schemas["TokenPair"]) {
  const s = { userName, accessToken: pair.accessToken, accessExpiresAt: expiresAt(pair), refreshToken: pair.refreshToken };
  (await cookies()).set(COOKIE, seal(s), COOKIE_OPTIONS);
}

export async function readSession(): Promise<Session | null> {
  const v = (await cookies()).get(COOKIE)?.value;
  return v ? unseal(v) : null;
}

export async function endSession() {
  const s = await readSession();
  if (s) await goClient().POST("/tokens/revoke", { body: { refreshToken: s.refreshToken } });
  (await cookies()).delete(COOKIE);
}

// Cookie に入れる方式では、Server Component から新しい Cookie を書けないので、401 の後の更新はしない（ログインの画面へ）
export async function renewAfter401(_s: Session, _rejected: string): Promise<Session | null> {
  return null;
}
