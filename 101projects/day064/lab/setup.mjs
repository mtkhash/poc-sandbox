// day64 ステップ1: 確かめ用の利用者を作る。 node setup.mjs
//   spof64a: プロフィールを見られる人（投稿を3つ）。画面のログイン（state.json）もこの人
//   spof64u01..10: ログインとリセットを回す人（メールを確認済みにする。リセットの宛先は1つにつき10分に3回まで）
import { chromium } from "playwright";
import fs from "node:fs";

const API = "http://127.0.0.1:8101", WEB = "http://localhost:8100", MAIL = "http://127.0.0.1:8025/api/v1";
export const PW = "spof-password-day64-river";
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms));

async function call(method, path, token, body) {
  const r = await fetch(API + path, {
    method,
    headers: { ...(token && { Authorization: `Bearer ${token}` }), ...(body && { "Content-Type": "application/json" }) },
    body: body && JSON.stringify(body),
  });
  const t = await r.text();
  if (!r.ok) throw new Error(`${method} ${path} ${r.status} ${t}`);
  return t ? JSON.parse(t) : null;
}

async function verifyToken(email, after) {
  for (let i = 0; i < 40; i++) {
    const r = await (await fetch(`${MAIL}/search?query=${encodeURIComponent(`to:${email} subject:"メールの確認"`)}&limit=1`)).json();
    const m = r.messages?.[0];
    if (m && new Date(m.Created).getTime() > after) {
      const text = (await (await fetch(`${MAIL}/message/${m.ID}`)).json()).Text;
      return text.match(/token=(\S+)/)[1];
    }
    await sleep(250);
  }
  throw new Error(`確認のメールが来ない: ${email}`);
}

async function user(name, email) {
  const t0 = Date.now() - 1000;
  try {
    await call("POST", "/users", null, { name, password: PW, displayName: name, ...(email && { email }) });
  } catch (e) {
    if (!String(e).includes(" 409 ")) throw e; // 2回目の実行
    return (await call("POST", "/tokens", null, { name, password: PW })).accessToken;
  }
  const tok = (await call("POST", "/tokens", null, { name, password: PW })).accessToken;
  if (email) await call("POST", "/email-verifications/confirm", tok, { token: await verifyToken(email, t0) });
  return tok;
}

const a = await user("spof64a");
if (!fs.existsSync("state.json")) for (let i = 1; i <= 3; i++) await call("POST", "/posts", a, { body: `spof64a の投稿 ${i}` });
// day64 ステップ2: SPOF_FROM..SPOF_POOL で足す（確認のメールは IP ごとに10通までなので、9人ずつ api を起こし直して作る）
const FROM = Number(process.env.SPOF_FROM || 1), POOL = Number(process.env.SPOF_POOL || 10);
for (let i = FROM; i <= POOL; i++) {
  const n = `spof64u${String(i).padStart(2, "0")}`;
  await user(n, `${n}@example.test`);
  console.log("作った", n);
}

if (process.env.SPOF_NO_LOGIN) process.exit(0);
const browser = await chromium.launch();
const ctx = await browser.newContext();
const page = await ctx.newPage();
await page.goto(`${WEB}/login`);
await page.fill('input[name="name"]', "spof64a");
await page.fill('input[name="password"]', PW);
await page.click('button:has-text("ログイン")');
await page.waitForURL(`${WEB}/`);
await ctx.storageState({ path: "state.json" });
console.log("画面のログインを state.json に置いた");
await browser.close();
