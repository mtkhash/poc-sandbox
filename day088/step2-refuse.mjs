// day88 ステップ2: アプリの戻り先と /v2 宛てのトークンで、断られる例と通る例を、Chromium（Playwright）で authorize を通して確かめる
// 使い方: node step2-refuse.mjs（day087 の node_modules の playwright を使う。SNS を :8100 で動かし、利用者 mobile88 を作っておく）
import { createRequire } from 'node:module';
import crypto from 'node:crypto';
const require = createRequire(new URL('../day087/', import.meta.url));
const { chromium } = require('playwright');

const ISS = 'http://localhost:8100', V2 = 'http://localhost:8101/v2', MCP = 'http://127.0.0.1:8104';
const REDIRECT = 'dev.example.refusetest:/callback';
const b64url = (b) => b.toString('base64url');

async function register(uris) {
  const r = await fetch(`${ISS}/oauth/register`, { method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ client_name: 'refuse-test', redirect_uris: uris, application_type: 'native', token_endpoint_auth_method: 'none' }) });
  return { status: r.status, body: await r.json() };
}
async function token(form) {
  const r = await fetch(`${ISS}/oauth/token`, { method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: new URLSearchParams(form).toString() });
  return { status: r.status, body: await r.json() };
}
const row = (what, status, detail) => console.log(`| ${what} | ${status} | ${detail} |`);

console.log('| 試したこと | status | 応答 |\n|---|---|---|');
let r = await register(['snsswift:/callback']);
row('DCR: ドットのないスキーム snsswift:/callback', r.status, r.body.error);
r = await register(['javascript:alert(1)']);
row('DCR: javascript:alert(1)', r.status, r.body.error);
r = await register([REDIRECT]);
row('DCR: dev.example.refusetest:/callback（native）', r.status, r.body.client_id ? 'client_id を発行' : r.body.error);
const clientID = r.body.client_id;

const browser = await chromium.launch();
const page = await browser.newPage();
await page.goto(`${ISS}/login`);
await page.getByLabel('名前（@の後ろ）').fill('mobile88');
await page.getByLabel('パスワード', { exact: true }).fill('day88-Mobile-pass-xyz');
await page.getByRole('button', { name: 'ログイン', exact: true }).click();
await page.waitForURL((u) => !u.pathname.startsWith('/login'));

// authorize → 許可 → Server Action の応答の x-action-redirect から、アプリに返るはずの URL を取る
async function authorize({ redirect = REDIRECT, resource = V2 } = {}) {
  const verifier = b64url(crypto.randomBytes(32));
  const challenge = b64url(crypto.createHash('sha256').update(verifier).digest());
  const q = new URLSearchParams({ response_type: 'code', client_id: clientID, redirect_uri: redirect, code_challenge: challenge,
    code_challenge_method: 'S256', state: 'st', scope: 'read write', resource });
  await page.goto(`${ISS}/oauth/authorize?${q}`);
  await page.waitForSelector('button:has-text("許可する"), p.error');
  const allow = page.getByRole('button', { name: '許可する' });
  if (!(await allow.count())) return { error: (await page.locator('p.error').textContent()) ?? (await page.textContent('main')) };
  const resp = page.waitForResponse((x) => x.request().method() === 'POST' && x.headers()['x-action-redirect']);
  await allow.click();
  const loc = (await resp).headers()['x-action-redirect'].split(';')[0];
  return { verifier, cb: new URL(loc) };
}

let a = await authorize({ redirect: 'dev.example.other:/callback' });
row('authorize: 登録にない戻り先 dev.example.other:/callback', '画面で止まる（戻さない）', a.error?.trim());
a = await authorize();
row('authorize: 登録した戻り先', '許可の後に戻る', `${a.cb.protocol}${a.cb.pathname}?code=…&state=${a.cb.searchParams.get('state')}&iss=${a.cb.searchParams.get('iss')}`);
let t = await token({ grant_type: 'authorization_code', code: a.cb.searchParams.get('code'), code_verifier: b64url(crypto.randomBytes(32)), redirect_uri: REDIRECT, client_id: clientID, resource: V2 });
row('token: verifier が違う（横取りした code）', t.status, `${t.body.error}: ${t.body.error_description}`);
t = await token({ grant_type: 'authorization_code', code: a.cb.searchParams.get('code'), code_verifier: a.verifier, redirect_uri: REDIRECT, client_id: clientID, resource: V2 });
row('token: 同じ code を正しい verifier で（失敗の後）', t.status, t.body.error ? `${t.body.error}: ${t.body.error_description}` : 'トークンを発行');

a = await authorize();
t = await token({ grant_type: 'authorization_code', code: a.cb.searchParams.get('code'), code_verifier: a.verifier, redirect_uri: REDIRECT, client_id: clientID, resource: V2 });
row('token: 新しい code を正しい verifier で', t.status, t.body.access_token ? `access（${t.body.expires_in} 秒）・refresh・scope=${t.body.scope}` : t.body.error);
const aud = JSON.parse(Buffer.from(t.body.access_token.split('.')[1], 'base64url')).aud;
let me = await fetch(`${V2}/me`, { headers: { Authorization: `Bearer ${t.body.access_token}` } });
row(`/v2/me: aud=${aud} のトークン`, me.status, me.status === 200 ? `name=${(await me.json()).name}` : (await me.json()).detail);

a = await authorize({ resource: MCP });
t = await token({ grant_type: 'authorization_code', code: a.cb.searchParams.get('code'), code_verifier: a.verifier, redirect_uri: REDIRECT, client_id: clientID, resource: MCP });
me = await fetch(`${V2}/me`, { headers: { Authorization: `Bearer ${t.body.access_token}` } });
row(`/v2/me: aud=${MCP}（MCP サーバー宛て）のトークン`, me.status, (await me.json()).detail);
await browser.close();
