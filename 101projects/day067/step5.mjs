// day67 ステップ5: 人の確認の画面。carol を確かめる人にして、
//   1. alice（確かめる人でない）は 403
//   2. carol の画面で、隠した block の 1 件を「戻す」→ alice の画面（BFF の作り置き）にすぐ戻るか
//   3. carol を表から外すと、同じトークンで次の要求から 403 になるか
//   4. carol と dave が同じ投稿に同時に「隠す」「残す」を決めると、どちらが残り、記録はどうなるか（10 回）
// node day067/step5.mjs   … out/step5-*.png に画面
import { execFileSync } from "node:child_process";
import { chromium } from "playwright";

const GO = "http://127.0.0.1:8101";
const WEB = "http://localhost:8100";
const SNS = new URL("../products/sns/", import.meta.url).pathname;
const OUT = new URL("./out/", import.meta.url).pathname;
const json = { "content-type": "application/json" };
const sql = (q) => execFileSync("docker", ["compose", "exec", "-T", "db", "psql", "-U", "app", "-d", "sns", "-At", "-F", "\t", "-c", q], { cwd: SNS, encoding: "utf8" }).trim();
const token = async (n) => (await (await fetch(`${GO}/tokens`, { method: "POST", headers: json, body: JSON.stringify({ name: n, password: `password-day67-${n}` }) })).json()).accessToken;
const call = (t, method, path, body) => fetch(`${GO}${path}`, { method, headers: { ...json, authorization: `Bearer ${t}` }, body: body && JSON.stringify(body) });

sql(`INSERT INTO moderators (user_id) SELECT id FROM users WHERE name IN ('carol', 'dave') ON CONFLICT DO NOTHING`);
const [alice, carol, dave] = await Promise.all(["alice", "carol", "dave"].map(token));

// 1. 確かめる人でない人
const target = sql(`SELECT p.id FROM posts p JOIN moderations m ON m.post_id = p.id WHERE m.verdict = 'block' AND p.hidden_at IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM moderation_decisions d WHERE d.post_id = p.id) ORDER BY p.created_at LIMIT 1`);
console.log("1. alice: 待ち行列", (await call(alice, "GET", "/moderation/queue")).status, "決定", (await call(alice, "POST", `/moderation/posts/${target}`, { action: "keep" })).status);

// 待ち行列の中身
const queue = await (await call(carol, "GET", "/moderation/queue")).json();
const kinds = {};
for (const it of queue) kinds[it.verdict] = (kinds[it.verdict] ?? 0) + 1;
console.log("   carol の待ち行列:", queue.length, "件", kinds, "鍵アカウントの投稿を含む:", queue.some((it) => it.author === "carol"));

// 2. 画面で戻す → alice の画面
const browser = await chromium.launch();
async function login(name) {
  const page = await (await browser.newContext()).newPage();
  await page.goto(`${WEB}/login`);
  await page.fill('input[name="name"]', name);
  await page.fill('input[name="password"]', `password-day67-${name}`);
  await page.click('button:has-text("ログイン")');
  await page.waitForURL(`${WEB}/`);
  return page;
}
const body = queue.find((it) => it.postId === target).body;
const ap = await login("alice");
const before = (await ap.content()).includes(body);
const cp = await login("carol");
await cp.goto(`${WEB}/moderation`);
await cp.screenshot({ path: `${OUT}step5-queue.png`, fullPage: true });
const item = cp.locator(`li[data-post="${target}"]`);
await item.locator('input[name="note"]').fill("名指しだが、前後の流れでは冗談として扱う（試し）");
const t0 = Date.now();
await item.locator('button[value="keep"]').click();
await item.waitFor({ state: "detached" });
const decidedMs = Date.now() - t0;
await ap.reload();
const after = (await ap.content()).includes(body);
console.log(`2. 戻す: alice の画面に ${before} → ${after}（決めてから画面が消えるまで ${decidedMs}ms）`, "記録:", sql(`SELECT action, note FROM moderation_decisions WHERE post_id = '${target}'`));

// 3. 外す
const q1 = (await call(carol, "GET", "/moderation/queue")).status;
sql(`DELETE FROM moderators WHERE user_id = (SELECT id FROM users WHERE name = 'carol')`);
const q2 = (await call(carol, "GET", "/moderation/queue")).status;
await cp.goto(`${WEB}/moderation`);
await cp.screenshot({ path: `${OUT}step5-revoked.png` });
console.log("3. carol を外す: 前", q1, "→ 後", q2, "（同じトークン）画面:", await cp.locator("p.error").textContent().catch(() => "-"));
sql(`INSERT INTO moderators (user_id) SELECT id FROM users WHERE name = 'carol'`);

// 4. 同時に決める
const race = queue.find((it) => it.postId !== target).postId;
const results = [];
for (let i = 0; i < 10; i++) {
  const [a, b] = await Promise.all([
    call(carol, "POST", `/moderation/posts/${race}`, { action: "hide", note: `race ${i} carol` }),
    call(dave, "POST", `/moderation/posts/${race}`, { action: "keep", note: `race ${i} dave` }),
  ]);
  const last = sql(`SELECT action FROM moderation_decisions WHERE post_id = '${race}' ORDER BY id DESC LIMIT 1`);
  const hidden = sql(`SELECT hidden_at IS NOT NULL FROM posts WHERE id = '${race}'`) === "t";
  results.push({ status: [a.status, b.status], last, hidden, same: (last === "hide") === hidden });
}
console.log("4. 同時: 記録", sql(`SELECT count(*) FROM moderation_decisions WHERE post_id = '${race}'`), "件。各回の最後の記録と状態:",
  results.map((r) => `${r.last}/${r.hidden ? "隠" : "出"}`).join(" "), "食い違い", results.filter((r) => !r.same).length);
await browser.close();
