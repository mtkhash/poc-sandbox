import "server-only";
import { createHash, randomBytes } from "node:crypto";
import { cookies } from "next/headers";
import { cache } from "react";
import { goClient, type Schemas } from "./api/client";
import { pool } from "./db";

// ブラウザ ↔ BFF は Cookie のセッション、BFF ↔ Go は JWT。ブラウザはトークンを一度も見ない
const COOKIE = "sid";
const SESSION_TTL_S = 7 * 24 * 60 * 60; // Go のリフレッシュトークンと同じ7日
const REFRESH_MARGIN_MS = 30_000; // 期限の30秒前から更新する（Go に着く前に切れないように）

export type Session = {
  sidHash: Buffer;
  userName: string;
  accessToken: string;
  accessExpiresAt: Date;
  refreshToken: string;
};

const hash = (v: string) => createHash("sha256").update(v).digest();
const expiresAt = (pair: Schemas["TokenPair"]) => new Date(Date.now() + pair.expiresIn * 1000);

// startSession は、Go から受け取ったトークンの組を BFF の DB に置き、ブラウザにはランダムな値の Cookie だけを渡す
export async function startSession(userName: string, pair: Schemas["TokenPair"]) {
  const sid = randomBytes(32).toString("base64url");
  await pool.query(
    `INSERT INTO bff_sessions (sid_hash, user_name, access_token, access_expires_at, refresh_token, expires_at)
     VALUES ($1, $2, $3, $4, $5, now() + make_interval(secs => $6))`,
    [hash(sid), userName, pair.accessToken, expiresAt(pair), pair.refreshToken, SESSION_TTL_S],
  );
  (await cookies()).set(COOKIE, sid, {
    httpOnly: true, // JS から読めない
    secure: true, // https でだけ送る（localhost は http でもブラウザが受け取る）
    sameSite: "lax", // 別のサイトからの POST には付かない
    path: "/",
    maxAge: SESSION_TTL_S,
  });
}

// readSession は、1つのリクエストの中で1回だけ DB を引く（React の cache。レイアウトとページの両方から呼んでも1回）。
// 期限が近ければ、ここで Go にリフレッシュを頼み、新しい組を DB に書き戻す
export const readSession = cache(async (): Promise<Session | null> => {
  const sid = (await cookies()).get(COOKIE)?.value;
  if (!sid) return null;
  const { rows } = await pool.query(
    `SELECT sid_hash, user_name, access_token, access_expires_at, refresh_token
     FROM bff_sessions WHERE sid_hash = $1 AND expires_at > now()`,
    [hash(sid)],
  );
  const r = rows[0];
  if (!r) return null;
  const s: Session = {
    sidHash: r.sid_hash,
    userName: r.user_name,
    accessToken: r.access_token,
    accessExpiresAt: r.access_expires_at,
    refreshToken: r.refresh_token,
  };
  if (s.accessExpiresAt.getTime() - Date.now() > REFRESH_MARGIN_MS) return s;
  return refresh(s);
});

async function refresh(s: Session): Promise<Session | null> {
  const { data } = await goClient().POST("/tokens/refresh", { body: { refreshToken: s.refreshToken } });
  if (!data) {
    // 使い回し・期限切れ・ログアウト済み。BFF のセッションも消す（Cookie は Server Component から消せないので残るが、引いても見つからない）
    await pool.query(`DELETE FROM bff_sessions WHERE sid_hash = $1`, [s.sidHash]);
    return null;
  }
  const next = { ...s, accessToken: data.accessToken, accessExpiresAt: expiresAt(data), refreshToken: data.refreshToken };
  await pool.query(
    `UPDATE bff_sessions SET access_token = $2, access_expires_at = $3, refresh_token = $4 WHERE sid_hash = $1`,
    [s.sidHash, next.accessToken, next.accessExpiresAt, next.refreshToken],
  );
  return next;
}

// endSession は、Go のリフレッシュトークンを使えなくし、BFF のセッションと Cookie を消す（Server Action からだけ呼ぶ）
export async function endSession() {
  const s = await readSession();
  if (s) {
    await goClient().POST("/tokens/revoke", { body: { refreshToken: s.refreshToken } });
    await pool.query(`DELETE FROM bff_sessions WHERE sid_hash = $1`, [s.sidHash]);
  }
  (await cookies()).delete(COOKIE);
}
