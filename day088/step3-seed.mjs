// day88 ステップ3: 種のデータ。mobilesim（アプリでログインしている人）が mobile88 をフォローし、mobile88 が 500 件投稿する。
// /v2 を OAuth のトークンで呼ぶ（Chromium で authorize を通す。step2-refuse.mjs と同じ流れ）
// 使い方: node step3-seed.mjs [件数]（SNS を :8100 で動かしておく）
import { createRequire } from 'node:module';
import crypto from 'node:crypto';
const require = createRequire(new URL('../day087/', import.meta.url));
const { chromium } = require('playwright');

const ISS = 'http://localhost:8100', V2 = 'http://localhost:8101/v2', REDIRECT = 'dev.example.seed:/callback';
const N = Number(process.argv[2] ?? 500);
const b64url = (b) => b.toString('base64url');

const reg = await (await fetch(`${ISS}/oauth/register`, { method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ client_name: 'seed', redirect_uris: [REDIRECT], application_type: 'native', token_endpoint_auth_method: 'none' }) })).json();

const browser = await chromium.launch();
async function tokenFor(name, password) {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(`${ISS}/login`);
  await page.getByLabel('名前（@の後ろ）').fill(name);
  await page.getByLabel('パスワード', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'ログイン', exact: true }).click();
  await page.waitForURL((u) => !u.pathname.startsWith('/login'));
  const verifier = b64url(crypto.randomBytes(32));
  const challenge = b64url(crypto.createHash('sha256').update(verifier).digest());
  const q = new URLSearchParams({ response_type: 'code', client_id: reg.client_id, redirect_uri: REDIRECT, code_challenge: challenge,
    code_challenge_method: 'S256', state: 'st', scope: 'read write', resource: V2 });
  await page.goto(`${ISS}/oauth/authorize?${q}`);
  const resp = page.waitForResponse((x) => x.request().method() === 'POST' && x.headers()['x-action-redirect']);
  await page.getByRole('button', { name: '許可する' }).click();
  const cb = new URL((await resp).headers()['x-action-redirect'].split(';')[0]);
  await ctx.close();
  const t = await (await fetch(`${ISS}/oauth/token`, { method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams({ grant_type: 'authorization_code', code: cb.searchParams.get('code'), code_verifier: verifier,
      redirect_uri: REDIRECT, client_id: reg.client_id, resource: V2 }).toString() })).json();
  return t.access_token;
}
// パスワードは手元の DB の実験用の利用者のもの（day88 ステップ2で作った）
const author = await tokenFor('mobile88', 'day88-Mobile-pass-xyz');
const reader = await tokenFor('mobilesim', 'quietriverstonebridge');
await browser.close();

// 回数の制限（429）は Retry-After だけ待って送り直す
async function call(tok, method, path, body) {
  for (;;) {
    const r = await fetch(`${V2}${path}`, { method, headers: { Authorization: `Bearer ${tok}`, ...(body ? { 'Content-Type': 'application/json' } : {}) },
      body: body ? JSON.stringify(body) : undefined });
    if (r.status !== 429) return r;
    await new Promise((s) => setTimeout(s, 1000 * Number(r.headers.get('retry-after') ?? 1)));
  }
}
let r = await call(reader, 'PUT', '/users/mobile88/follow');
console.log('follow', r.status, await r.text());
r = await call(author, 'POST', '/me/follow-requests/mobilesim'); // 鍵アカウントなら承認する（なければ 404 でよい）
console.log('approve', r.status);
const t0 = Date.now();
let ok = 0;
for (let i = 1; i <= N; i++) {
  r = await call(author, 'POST', '/posts', { body: `種の投稿 ${i} / ${N}。スクロールとメモリを測るための文です。` });
  if (r.status === 201) ok++; else console.log('post', i, r.status, await r.text());
}
console.log(`posts ${ok}/${N} in ${((Date.now() - t0) / 1000).toFixed(1)}s`);
r = await call(reader, 'GET', '/timeline?limit=50');
const page = await r.json();
console.log('timeline first page', page.items.length, 'nextCursor', page.nextCursor ? 'あり' : 'null');
