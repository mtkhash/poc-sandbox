// ステップ3: アクセシビリティツリー（CDP）で、止まる所ごとの名前・役割・説明・状態と、ローターに出る一覧を取る
import { BASE, PASSWORD, STATE, launch } from "./lib.mjs";

const browser = await launch();

// フォーカスのある要素の、ツリーの節
async function focused(page, cdp) {
  const { result } = await cdp.send("Runtime.evaluate", { expression: "document.activeElement" });
  const { nodes } = await cdp.send("Accessibility.getPartialAXTree", { objectId: result.objectId, fetchRelatives: false });
  return fmt(nodes.find((n) => !n.ignored) ?? nodes[0]);
}
function fmt(n) {
  const props = Object.fromEntries((n.properties ?? []).map((p) => [p.name, p.value.value]));
  const states = ["pressed", "checked", "required", "invalid", "disabled", "focused"].filter((k) => props[k] !== undefined && props[k] !== false && props[k] !== "false").map((k) => `${k}=${props[k]}`);
  return { role: n.role?.value, name: n.name?.value ?? "", desc: n.description?.value ?? "", value: n.value?.value ?? "", states: states.join(" ") };
}
const line = (x) => [x.role, JSON.stringify(x.name), x.desc ? `説明=${JSON.stringify(x.desc)}` : "", x.value ? `値=${JSON.stringify(x.value)}` : "", x.states].filter(Boolean).join("  ");

async function rotor(page, label) {
  const cdp = await page.context().newCDPSession(page);
  const { nodes } = await cdp.send("Accessibility.getFullAXTree");
  const live = nodes.filter((n) => !n.ignored).map(fmt);
  const by = (roles) => live.filter((x) => roles.includes(x.role));
  console.log(`\n## ${label} の見出し`, JSON.stringify(by(["heading"]).map((x) => x.name)));
  console.log(`## ${label} のランドマーク`, JSON.stringify(by(["banner", "navigation", "main", "contentinfo", "complementary", "region", "form", "search"]).map((x) => `${x.role}:${x.name}`)));
  console.log(`## ${label} のリンク`, JSON.stringify(by(["link"]).map((x) => x.name)));
  console.log(`## ${label} のフォームの部品`, JSON.stringify(by(["textbox", "button", "checkbox"]).map((x) => `${x.role}:${x.name}`)));
}

// 1) d85b が d85a の投稿に 2 つ いいね → d85a の画面に未読の知らせが出る
const A = await browser.newContext({ storageState: STATE, viewport: { width: 1280, height: 900 } });
const a = await A.newPage();
await a.goto(`${BASE}/`, { waitUntil: "networkidle" });
await a.waitForTimeout(1000); // 知らせの接続
const B = await browser.newContext();
const b = await B.newPage();
await b.goto(`${BASE}/login`);
await b.fill('input[name="name"]', "d85b");
await b.fill('input[name="password"]', PASSWORD);
await b.click('button:has-text("ログイン")');
await b.waitForURL(`${BASE}/`);
await b.goto(`${BASE}/u/d85a`, { waitUntil: "networkidle" });
const likes = b.locator('.post-actions button[aria-pressed="false"]');
for (let i = 0; i < 2; i++) { await likes.first().click(); await b.waitForTimeout(800); }
await a.locator(".badge").waitFor({ timeout: 10000 });
console.log("# バッジの見た目", await a.locator(".notice-badge").innerText());

// 2) d85a のホームを Tab で一巡し、止まる所のツリーの節
const cdp = await A.newCDPSession(a);
console.log("\n# ホームの止まる所（ツリー）");
for (let i = 0; i < 20; i++) {
  await a.keyboard.press("Tab");
  const x = await focused(a, cdp);
  if (x.role === "RootWebArea") break;
  console.log(i + 1, line(x));
}
await rotor(a, "ホーム");

// 3) 画像付きの投稿（d85b のプロフィール）
await a.goto(`${BASE}/u/d85b`, { waitUntil: "networkidle" });
await rotor(a, "プロフィール（d85b）");

// 4) ログインの失敗: パスワードの欄で Enter
const C = await browser.newContext();
const c = await C.newPage();
const ccdp = await C.newCDPSession(c);
await c.goto(`${BASE}/login`, { waitUntil: "networkidle" });
await c.fill('input[name="name"]', "d85a");
await c.fill('input[name="password"]', "違うパスワード違うパスワード");
await c.focus('input[name="password"]');
await c.keyboard.press("Enter");
await c.locator(".error").first().waitFor();
await c.waitForTimeout(500);
console.log("\n# ログインの失敗の後のフォーカス", line(await focused(c, ccdp)));
console.log("# エラーの文", await c.locator(".error").allInnerTexts());
await c.focus('input[name="password"]');
console.log("# パスワードの欄に戻した時", line(await focused(c, ccdp)));
await rotor(c, "ログイン（失敗の後）");
await browser.close();
