import "server-only";
import { createHash, randomBytes } from "node:crypto";
import { cookies } from "next/headers";
import { goClient, type Schemas } from "./api/client";
import { pool } from "./db";
import { decrypt, encrypt } from "./seal";
import { COOKIE_OPTIONS, expiresAt, REFRESH_MARGIN_MS, SESSION_TTL_S, type Session } from "./session-shared";

// 表に置く方式（BFF_SESSION_STORE=db、既定）。ブラウザの Cookie はランダムな値だけで、トークンの組は bff_sessions に置く
const COOKIE = "sid";

type DbSession = Session & { sidHash: Buffer };

const hash = (v: string) => createHash("sha256").update(v).digest();

// 表のトークンは暗号化して置く。BFF は Go へそのまま送るので一方通行のハッシュにはできず、平文だと表が漏れた時に
// リフレッシュトークン（7日）でなりすませる。鍵は DB の外（環境変数）に置き、表だけが漏れても使えないようにする。
// 行の sid_hash を aad にし、暗号文を別の行に写しても復号できないようにする
const tokenKey = Buffer.from(process.env.BFF_TOKEN_KEY ?? "bG9jYWwtb25seS1iZmYtdG9rZW4ta2V5LWRheTI1ISE=", "base64");
if (tokenKey.length !== 32) throw new Error("BFF_TOKEN_KEY は32バイトを base64 にしたものにしてください");
const enc = (token: string, sidHash: Buffer) => encrypt(tokenKey, token, sidHash);
const dec = (b: Buffer, sidHash: Buffer) => decrypt(tokenKey, b, sidHash);

// startSession は、Go から受け取ったトークンの組を BFF の DB に置き、ブラウザにはランダムな値の Cookie だけを渡す
export async function startSession(userName: string, pair: Schemas["TokenPair"]) {
  const sid = randomBytes(32).toString("base64url");
  const h = hash(sid);
  await pool.query(
    `INSERT INTO bff_sessions (sid_hash, user_name, access_token_enc, access_expires_at, refresh_token_enc, expires_at)
     VALUES ($1, $2, $3, $4, $5, now() + make_interval(secs => $6))`,
    [h, userName, enc(pair.accessToken, h), expiresAt(pair), enc(pair.refreshToken, h), SESSION_TTL_S],
  );
  // 期限切れの行を消す（day60 ステップ4）。それまでは、ログアウトか 401 の時に自分の行を消すだけで、来なくなった人の行
  // （名前と、暗号化したトークン）が残り続けた（189 行中 38 行）。ログインのたびに少しずつ消し、ログインを待たせない量に限る
  await pool.query(
    `DELETE FROM bff_sessions WHERE sid_hash IN (SELECT sid_hash FROM bff_sessions WHERE expires_at < now() LIMIT 100)`,
  );
  (await cookies()).set(COOKIE, sid, COOKIE_OPTIONS);
}

// readSession は、期限が近ければ、ここで Go にリフレッシュを頼み、新しい組を DB に書き戻す
export async function readSession(): Promise<DbSession | null> {
  const sid = (await cookies()).get(COOKIE)?.value;
  if (!sid) return null;
  const { rows } = await pool.query(
    `SELECT sid_hash, user_name, access_token_enc, access_expires_at, refresh_token_enc
     FROM bff_sessions WHERE sid_hash = $1 AND expires_at > now()`,
    [hash(sid)],
  );
  const r = rows[0];
  if (!r) return null;
  let s: DbSession;
  try {
    s = {
      sidHash: r.sid_hash,
      userName: r.user_name,
      accessToken: dec(r.access_token_enc, r.sid_hash),
      accessExpiresAt: r.access_expires_at,
      refreshToken: dec(r.refresh_token_enc, r.sid_hash),
    };
  } catch {
    return null; // 鍵が替わった・暗号文が別の行から写された。ログインしていない扱いにする
  }
  if (s.accessExpiresAt.getTime() - Date.now() > REFRESH_MARGIN_MS) return s;
  return refresh(s);
}

// refresh は、同じセッションの更新を1本に絞る。同時に2本が同じリフレッシュトークンを Go に出すと、
// 2本目が「使い回し」と判定されて鎖ごと止められ、本人がログアウトされた（ステップ3）。
// 行を FOR UPDATE でロックし、待たされた側は読み直して、先の更新が済んでいればその組を使う。
// ロックは DB にあるので、Next.js を何台に増やしても効く（プロセスの中のロックでは、台をまたぐとぶつかる）
// rejected を渡すと、期限に関係なく更新する（Go がそのアクセストークンを 401 で断った時。ステップ6）。
// 待っている間に別のリクエストが更新し終えていれば（表のトークンが rejected と違えば）、それを使う
async function refresh(s: DbSession, rejected?: string): Promise<DbSession | null> {
  const c = await pool.connect();
  try {
    await c.query("BEGIN");
    const { rows } = await c.query(
      `SELECT access_token_enc, access_expires_at, refresh_token_enc FROM bff_sessions WHERE sid_hash = $1 FOR UPDATE`,
      [s.sidHash],
    );
    const r = rows[0];
    if (!r) {
      await c.query("ROLLBACK");
      return null;
    }
    const cur = {
      ...s,
      accessToken: dec(r.access_token_enc, s.sidHash),
      accessExpiresAt: r.access_expires_at as Date,
      refreshToken: dec(r.refresh_token_enc, s.sidHash),
    };
    const done = rejected ? cur.accessToken !== rejected : cur.accessExpiresAt.getTime() - Date.now() > REFRESH_MARGIN_MS;
    if (done) {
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
      `UPDATE bff_sessions SET access_token_enc = $2, access_expires_at = $3, refresh_token_enc = $4 WHERE sid_hash = $1`,
      [s.sidHash, enc(next.accessToken, s.sidHash), next.accessExpiresAt, enc(next.refreshToken, s.sidHash)],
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

// replaceSession は、今のセッションのトークンの組を、Go から受け取った新しい組に書き直す（day60 ステップ6）。
// 2段目を有効にすると、Go はほかの端末と一緒にこの画面の組も止め、新しい組を1つだけ返す。書き直さないと、次の表示で
// 古い組が 401 → リフレッシュも 401 になり、有効にした本人がログアウトされる
export async function replaceSession(s: Session, pair: Schemas["TokenPair"]) {
  if (!("sidHash" in s)) return;
  const h = (s as DbSession).sidHash;
  await pool.query(
    `UPDATE bff_sessions SET access_token_enc = $2, access_expires_at = $3, refresh_token_enc = $4 WHERE sid_hash = $1`,
    [h, enc(pair.accessToken, h), expiresAt(pair), enc(pair.refreshToken, h)],
  );
}

export async function renewAfter401(s: Session, rejected: string): Promise<Session | null> {
  return "sidHash" in s ? refresh(s as DbSession, rejected) : null;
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
