// day60 ステップ1: 消す人（quit60）と、その人と関わる友だち（friend60）を作り、あらゆる置き場所に痕跡を残す。
//   投稿・画像・フォロー・いいね（友だちの知らせに名前が入る）・API キー・リフレッシュトークン・画面のログイン（BFF のセッション）
//   node setup1.mjs > out1/setup.json
import { chromium } from "playwright";
import zlib from "node:zlib";

const API = process.env.API || "http://127.0.0.1:8101";
const WEB = process.env.WEB || "http://localhost:8100";
const PW = "quit-password-day60-xyz";
const tag = process.env.TAG || "";
const QUIT = `quit60${tag}`, FRIEND = `friend60${tag}`;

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

// 8x8 の赤い PNG（標準ライブラリだけで作る）
function png() {
  const chunk = (type, data) => {
    const len = Buffer.alloc(4); len.writeUInt32BE(data.length);
    const td = Buffer.concat([Buffer.from(type), data]);
    const crc = Buffer.alloc(4); crc.writeUInt32BE(zlib.crc32(td));
    return Buffer.concat([len, td, crc]);
  };
  const ihdr = Buffer.alloc(13); ihdr.writeUInt32BE(8, 0); ihdr.writeUInt32BE(8, 4); ihdr[8] = 8; ihdr[9] = 2;
  const raw = Buffer.concat(Array.from({ length: 8 }, () => Buffer.from([0, ...Array(8).fill([255, 0, 0]).flat()])));
  return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk("IHDR", ihdr), chunk("IDAT", zlib.deflateSync(raw)), chunk("IEND", Buffer.alloc(0))]);
}

const reg = async (name, dn) => call("POST", "/users", null, { name, password: PW, displayName: dn });
const login = async (name) => call("POST", "/tokens", null, { name, password: PW });

await reg(QUIT, "退会する人");
await reg(FRIEND, "友だち");
const q = await login(QUIT), f = await login(FRIEND);

// 画像を置いて、投稿に添える
const img = png();
const up = await call("POST", "/uploads", q.accessToken, { contentType: "image/png", size: img.length });
const put = await fetch(up.put.url, { method: "PUT", headers: up.put.headers || { "Content-Type": "image/png" }, body: img });
if (!put.ok) throw new Error(`PUT ${put.status} ${await put.text()}`);
await call("POST", `/uploads/${up.id}/complete`, q.accessToken);
const post = await call("POST", "/posts", q.accessToken, { body: `${QUIT} の個人的な投稿（画像つき）`, mediaIds: [up.id] });
await call("POST", "/posts", q.accessToken, { body: `${QUIT} の2つ目の投稿` });
const fpost = await call("POST", "/posts", f.accessToken, { body: `${FRIEND} の投稿` });

// フォローといいね（quit60 が友だちの投稿にいいね → 友だちの知らせに quit60 の名前が入る）
await call("PUT", `/users/${FRIEND}/follow`, q.accessToken);
await call("PUT", `/users/${QUIT}/follow`, f.accessToken);
await call("PUT", `/posts/${fpost.id}/like`, q.accessToken);
await call("PUT", `/posts/${post.id}/like`, f.accessToken);

const key = await call("POST", "/me/api-keys", q.accessToken, { name: "退会前のキー", scopes: ["read", "write"] });
const got = await call("GET", `/posts/${post.id}`, q.accessToken);

// 画面からもログインして、BFF のセッションを作る
const browser = await chromium.launch();
const ctx = await browser.newContext();
const page = await ctx.newPage();
await page.goto(`${WEB}/login`);
await page.fill('input[name="name"]', QUIT);
await page.fill('input[name="password"]', PW);
await page.click('button:has-text("ログイン")');
await page.waitForURL(`${WEB}/`);
await page.goto(`${WEB}/users/${QUIT}`);
const cookie = (await ctx.cookies()).map((x) => `${x.name}=${x.value}`).join("; ");
await browser.close();

console.log(JSON.stringify({ quit: QUIT, friend: FRIEND, access: q.accessToken, refresh: q.refreshToken, apiKey: key.key ?? key.secret ?? key, cookie, postId: post.id, uploadId: up.id, media: got.media }, null, 1));
