import "server-only";
import { createHash, randomBytes } from "node:crypto";
import { cookies } from "next/headers";
import { goClient, type Schemas } from "./api/client";
import { pool } from "./db";
import { COOKIE_OPTIONS, expiresAt, REFRESH_MARGIN_MS, SESSION_TTL_S, type Session } from "./session-shared";

// 表に置く方式（BFF_SESSION_STORE=db、既定）。ブラウザの Cookie はランダムな値だけで、トークンの組は bff_sessions に置く
const COOKIE = "sid";

type DbSession = Session & { sidHash: Buffer };

const hash = (v: string) => createHash("sha256").update(v).digest();

// startSession は、Go から受け取ったトークンの組を BFF の DB に置き、ブラウザにはランダムな値の Cookie だけを渡す
export async function startSession(userName: string, pair: Schemas["TokenPair"]) {
  const sid = randomBytes(32).toString("base64url");
  await pool.query(
    `INSERT INTO bff_sessions (sid_hash, user_name, access_token, access_expires_at, refresh_token, expires_at)
     VALUES ($1, $2, $3, $4, $5, now() + make_interval(secs => $6))`,
    [hash(sid), userName, pair.accessToken, expiresAt(pair), pair.refreshToken, SESSION_TTL_S],
  );
  (await cookies()).set(COOKIE, sid, COOKIE_OPTIONS);
}

// readSession は、期限が近ければ、ここで Go にリフレッシュを頼み、新しい組を DB に書き戻す
export async function readSession(): Promise<DbSession | null> {
  const sid = (await cookies()).get(COOKIE)?.value;
  if (!sid) return null;
  const { rows } = await pool.query(
    `SELECT sid_hash, user_name, access_token, access_expires_at, refresh_token
     FROM bff_sessions WHERE sid_hash = $1 AND expires_at > now()`,
    [hash(sid)],
  );
  const r = rows[0];
  if (!r) return null;
  const s: DbSession = {
    sidHash: r.sid_hash,
    userName: r.user_name,
    accessToken: r.access_token,
    accessExpiresAt: r.access_expires_at,
    refreshToken: r.refresh_token,
  };
  if (s.accessExpiresAt.getTime() - Date.now() > REFRESH_MARGIN_MS) return s;
  return refresh(s);
}

// refresh は、同じセッションの更新を1本に絞る。同時に2本が同じリフレッシュトークンを Go に出すと、
// 2本目が「使い回し」と判定されて鎖ごと止められ、本人がログアウトされた（ステップ3）。
// 行を FOR UPDATE でロックし、待たされた側は読み直して、先の更新が済んでいればその組を使う。
// ロックは DB にあるので、Next.js を何台に増やしても効く（プロセスの中のロックでは、台をまたぐとぶつかる）
async function refresh(s: DbSession): Promise<DbSession | null> {
  const c = await pool.connect();
  try {
    await c.query("BEGIN");
    const { rows } = await c.query(
      `SELECT access_token, access_expires_at, refresh_token FROM bff_sessions WHERE sid_hash = $1 FOR UPDATE`,
      [s.sidHash],
    );
    const r = rows[0];
    if (!r) {
      await c.query("ROLLBACK");
      return null;
    }
    const cur = { ...s, accessToken: r.access_token, accessExpiresAt: r.access_expires_at as Date, refreshToken: r.refresh_token };
    if (cur.accessExpiresAt.getTime() - Date.now() > REFRESH_MARGIN_MS) {
      await c.query("COMMIT"); // 待っている間に、先のリクエストが更新し終えた
      return cur;
    }
    const { data } = await goClient().POST("/tokens/refresh", { body: { refreshToken: cur.refreshToken } });
    if (!data) {
      // 期限切れ・ログアウト済み・使い回し。BFF のセッションも消す（Cookie は Server Component から消せないので残るが、引いても見つからない）
      await c.query(`DELETE FROM bff_sessions WHERE sid_hash = $1`, [s.sidHash]);
      await c.query("COMMIT");
      return null;
    }
    const next = { ...s, accessToken: data.accessToken, accessExpiresAt: expiresAt(data), refreshToken: data.refreshToken };
    await c.query(
      `UPDATE bff_sessions SET access_token = $2, access_expires_at = $3, refresh_token = $4 WHERE sid_hash = $1`,
      [s.sidHash, next.accessToken, next.accessExpiresAt, next.refreshToken],
    );
    await c.query("COMMIT");
    return next;
  } catch (e) {
    await c.query("ROLLBACK");
    throw e;
  } finally {
    c.release();
  }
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
