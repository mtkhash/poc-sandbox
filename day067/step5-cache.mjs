// day67 ステップ5: 人が決めた後、BFF の作り置き（ログインしていない人の /u/<名前> は 'use cache' の publicPosts、札 posts:<名前>）に
// すぐ効くか。dave の投稿で、出ている 1 件を「隠す」、隠れている 1 件を「戻す」を carol（確かめる人）が決め、
// ログインなしの画面と alice の画面を読み直す
// node day067/step5-cache.mjs
import { execFileSync } from "node:child_process";
import { chromium } from "playwright";

const GO = "http://127.0.0.1:8101";
const WEB = "http://localhost:8100";
const SNS = new URL("../products/sns/", import.meta.url).pathname;
const json = { "content-type": "application/json" };
const sql = (q) => execFileSync("docker", ["compose", "exec", "-T", "db", "psql", "-U", "app", "-d", "sns", "-At", "-F", "\t", "-c", q], { cwd: SNS, encoding: "utf8" }).trim();
const carol = (await (await fetch(`${GO}/tokens`, { method: "POST", headers: json, body: JSON.stringify({ name: "carol", password: "password-day67-carol" }) })).json()).accessToken;
const decide = (id, action) =>
  fetch(`${GO}/moderation/posts/${id}`, { method: "POST", headers: { ...json, authorization: `Bearer ${carol}` }, body: JSON.stringify({ action, note: "作り置きの確かめ" }) });

const rows = sql(`SELECT p.id, p.hidden_at IS NOT NULL, coalesce(p.body, '') FROM posts p JOIN users u ON u.id = p.author_id JOIN moderations m ON m.post_id = p.id
  WHERE u.name = 'dave' AND m.verdict = 'block'`).split("\n").map((l) => l.split("\t"));
const shown = rows.find((r) => r[1] === "f")[0];
const hidden = rows.find((r) => r[1] === "t")[0];
// 本文は暗号の列にあるので、本人（dave）の投稿一覧から取る
const dave = (await (await fetch(`${GO}/tokens`, { method: "POST", headers: json, body: JSON.stringify({ name: "dave", password: "password-day67-dave" }) })).json()).accessToken;
const own = await (await fetch(`${GO}/users/dave/posts?limit=50`, { headers: { authorization: `Bearer ${dave}` } })).json();
const list = Array.isArray(own) ? own : Object.values(own).find(Array.isArray);
const body = (id) => list.find((p) => p.id === id).body;

const browser = await chromium.launch();
const anon = await (await browser.newContext()).newPage();
const alice = await (await browser.newContext()).newPage();
await alice.goto(`${WEB}/login`);
await alice.fill('input[name="name"]', "alice");
await alice.fill('input[name="password"]', "password-day67-alice");
await alice.click('button:has-text("ログイン")');
await alice.waitForURL(`${WEB}/`);
const look = async () => {
  await anon.goto(`${WEB}/u/dave`);
  await alice.goto(`${WEB}/u/dave`);
  const a = await anon.content();
  const b = await alice.content();
  return `ログインなし: 出ている=${a.includes(body(shown))}・隠れた=${a.includes(body(hidden))} / alice: 出ている=${b.includes(body(shown))}・隠れた=${b.includes(body(hidden))}`;
};
console.log("前  ", await look());
await look(); // 2 回目（作り置きから）
const s1 = (await decide(shown, "hide")).status;
const s2 = (await decide(hidden, "keep")).status;
console.log(`決定 ${s1} ${s2}`);
console.log("直後", await look());
await browser.close();
