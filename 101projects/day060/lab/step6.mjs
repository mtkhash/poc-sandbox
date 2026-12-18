// day60 ステップ6: 2段目（TOTP）を有効にした時、ほかのセッションが止まるか。
//   node step6.mjs api   … mfa60{TAG}: 攻撃者役の組 A と API キー、本人の組 B で有効にして、それぞれの入口を叩く
//   node step6.mjs time  … confirm の処理時間（N 人、1人1回）
//   node step6.mjs ui    … 画面（BFF の Cookie）で有効にして、そのまま /settings が開けるか
// 環境変数 TAG（利用者の名前の後ろ）・N（time の人数、既定 15）。結果は JSON で標準出力へ
import { createHmac } from "node:crypto";
import { execSync } from "node:child_process";

const API = process.env.API || "http://127.0.0.1:8101";
const WEB = process.env.WEB || "http://localhost:8100";
const PW = "mfa-password-day60-xyz";
const TAG = process.env.TAG || "";

async function call(method, path, token, body) {
  const t0 = performance.now();
  const r = await fetch(API + path, {
    method,
    headers: { ...(token && { Authorization: `Bearer ${token}` }), ...(body && { "Content-Type": "application/json" }) },
    body: body && JSON.stringify(body),
  });
  const ms = performance.now() - t0;
  const text = await r.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch {}
  return { status: r.status, data, ms };
}
const must = async (...a) => {
  const r = await call(...a);
  if (r.status >= 300) throw new Error(`${a[0]} ${a[1]} ${r.status} ${JSON.stringify(r.data)}`);
  return r;
};

// RFC 6238（SHA-1・6桁・30秒）。秘密は base32
function b32(s) {
  const al = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = "";
  for (const c of s.replace(/=+$/, "")) bits += al.indexOf(c).toString(2).padStart(5, "0");
  return Buffer.from(bits.match(/.{8}/g).map((b) => parseInt(b, 2)));
}
export function totp(secret, t = Date.now()) {
  const step = BigInt(Math.floor(t / 1000 / 30));
  const msg = Buffer.alloc(8);
  msg.writeBigUInt64BE(step);
  const h = createHmac("sha1", b32(secret)).update(msg).digest();
  const o = h[h.length - 1] & 15;
  return String((h.readUInt32BE(o) & 0x7fffffff) % 1e6).padStart(6, "0");
}

const reg = (name) => call("POST", "/users", null, { name, password: PW, displayName: "2段目を足す人" });
// ログインの上限のバケツ（Redis の rl:login:*）を空にする。測る間、同じ IP から何十回もログインするため
const clearRL = () => execSync(`docker compose -f ${new URL("../../products/sns/compose.yaml", import.meta.url).pathname} exec -T redis sh -c "redis-cli --scan --pattern 'rl:*' | xargs -r redis-cli del"`, { stdio: "ignore" });

// ログインは IP ごとの上限（day31）に当たるので、429 なら言われた秒数だけ待って、もう一度
async function login(name) {
  for (;;) {
    const r = await call("POST", "/tokens", null, { name, password: PW });
    if (r.status !== 429) {
      if (r.status >= 300) throw new Error(`POST /tokens ${r.status} ${JSON.stringify(r.data)}`);
      return r.data;
    }
    await new Promise((ok) => setTimeout(ok, 1000 * (Number(r.data?.detail?.match(/(\d+) 秒/)?.[1]) || 1)));
  }
}

async function enable(access) {
  const s = await must("POST", "/me/totp", access, { password: PW });
  return call("POST", "/me/totp/confirm", access, { code: totp(s.data.secret) });
}

async function apiRun() {
  const name = `mfa60${TAG}`;
  if ((await reg(name)).status !== 201) throw new Error(`${name} はもういる。TAG を替える`);
  const A = await login(name); // 攻撃者役（パスワードを盗んで先にログインしていた）
  const B = await login(name); // 本人
  const key = (await must("POST", "/me/api-keys", B.accessToken, { name: "連携", scopes: ["read"] })).data;
  const keyRaw = key.key ?? key.secret;
  const out = { name };
  out.before = {
    A_jwt: (await call("GET", "/me", A.accessToken)).status,
    B_jwt: (await call("GET", "/me", B.accessToken)).status,
  };
  const c = await enable(B.accessToken);
  const tc = performance.now();
  out.confirm = { status: c.status, ms: +c.ms.toFixed(1), session: c.data?.session ? "あり" : "なし", recoveryCodes: c.data?.recoveryCodes?.length };
  // A の JWT が 401 になるまで（直す前は 5 分の期限まで 200 のはずなので、2 秒で打ち切る）
  let first401 = null, tries = 0;
  while (performance.now() - tc < 2000) {
    tries++;
    if ((await call("GET", "/me", A.accessToken)).status === 401) { first401 = +(performance.now() - tc).toFixed(1); break; }
  }
  out.A_jwt_401_after_ms = first401;
  out.A_jwt_tries = tries;
  out.after = {
    A_jwt: (await call("GET", "/me", A.accessToken)).status,
    A_refresh: (await call("POST", "/tokens/refresh", null, { refreshToken: A.refreshToken })).status,
    B_jwt: (await call("GET", "/me", B.accessToken)).status,
    B_refresh: (await call("POST", "/tokens/refresh", null, { refreshToken: B.refreshToken })).status,
    apiKey: (await call("GET", "/v2/me", keyRaw)).status,
  };
  if (c.data?.session) {
    const N = c.data.session;
    out.after.new_jwt = (await call("GET", "/me", N.accessToken)).status;
    const r = await call("POST", "/tokens/refresh", null, { refreshToken: N.refreshToken });
    out.after.new_refresh = r.status;
  }
  const pw = await call("POST", "/tokens", null, { name, password: PW });
  out.after.password_only = `${pw.status} ${pw.data?.accessToken ? "トークンあり" : pw.data?.mfaToken ? "切符（2段目を求める）" : JSON.stringify(pw.data)}`;
  return out;
}

async function timeRun() {
  const n = Number(process.env.N || 15);
  const ms = [];
  for (let i = 0; i < n; i++) {
    const name = `mfa60${TAG}t${i}`;
    if ((await reg(name)).status !== 201) throw new Error(`${name} はもういる。TAG を替える`);
    clearRL(); // totp: のバケツも IP ごとに数える
    // ほかの端末の鎖を 3 本持たせる（止める行がある状態で測る）
    for (let k = 0; k < 3; k++) await login(name);
    const me = await login(name);
    const c = await enable(me.accessToken);
    if (c.status !== 200) throw new Error(`confirm ${c.status} ${JSON.stringify(c.data)}`);
    ms.push(c.ms);
  }
  const s = [...ms].sort((a, b) => a - b);
  const q = (p) => +s[Math.min(s.length - 1, Math.floor(p * s.length))].toFixed(1);
  return { n, p50: q(0.5), p90: q(0.9), min: +s[0].toFixed(1), max: +s.at(-1).toFixed(1) };
}

async function uiRun() {
  const { chromium } = await import("playwright");
  const name = `mfa60${TAG}ui`;
  if ((await reg(name)).status !== 201) throw new Error(`${name} はもういる。TAG を替える`);
  const A = await login(name); // 攻撃者役
  const browser = await chromium.launch();
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(`${WEB}/login`);
  await page.fill('input[name="name"]', name);
  await page.fill('input[name="password"]', PW);
  await page.click('button:has-text("ログイン")');
  await page.waitForURL(`${WEB}/`);
  await page.goto(`${WEB}/settings`);
  await page.fill('form:has(button:has-text("はじめる")) input[name="password"]', PW);
  await page.click('button:has-text("はじめる")');
  const secret = (await page.locator("code").first().textContent()).trim();
  await page.fill('form:has(button:has-text("有効にする")) input[name="code"]', totp(secret));
  await page.click('button:has-text("有効にする")');
  const shown = await page.locator("text=2 段階認証を有効にしました").count().catch(() => 0);
  await page.waitForSelector("text=2 段階認証を有効にしました", { timeout: 5000 }).catch(() => {});
  const cookie = (await ctx.cookies()).map((x) => `${x.name}=${x.value}`).join("; ");
  await browser.close();
  // 同じ Cookie で、ログインし直さずに設定の画面を開く（リダイレクトは追わない）
  const r = await fetch(`${WEB}/settings`, { headers: { Cookie: cookie }, redirect: "manual" });
  const html = await r.text();
  // 間を空けて、もう一度（BFF が古い組を持っていれば、Go の 401 → リフレッシュも 401 → ログインへ）
  const r2 = await fetch(`${WEB}/settings`, { headers: { Cookie: cookie }, redirect: "manual" });
  const html2 = await r2.text();
  return {
    name,
    enabled_message: shown > 0 || html.includes("有効です") ? "出た" : "出ない",
    settings_1: `${r.status} ${r.headers.get("location") ?? ""} 名前の出現=${html.split(name).length - 1} 有効です=${html.includes("有効です")}`,
    settings_2: `${r2.status} ${r2.headers.get("location") ?? ""} 名前の出現=${html2.split(name).length - 1}`,
    A_jwt: (await call("GET", "/me", A.accessToken)).status,
    A_refresh: (await call("POST", "/tokens/refresh", null, { refreshToken: A.refreshToken })).status,
  };
}

const mode = process.argv[2] || "api";
clearRL();
const res = mode === "time" ? await timeRun() : mode === "ui" ? await uiRun() : await apiRun();
console.log(JSON.stringify(res, null, 1));
