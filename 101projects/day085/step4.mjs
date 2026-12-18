// ステップ4: 直した後、知らせのバッジが出ているホームを明暗で axe にかけ、止まる所のツリーの名前・説明を取り直す
// （8 画面 × 明暗の測り直しは node step1.mjs > step4-axe.tsv）
import { BASE, PASSWORD, STATE, axe, launch } from "./lib.mjs";

const browser = await launch();
const B = await browser.newContext();
const b = await B.newPage();
await b.goto(`${BASE}/login`);
await b.fill('input[name="name"]', "d85b");
await b.fill('input[name="password"]', PASSWORD);
await b.click('button:has-text("ログイン")');
await b.waitForURL(`${BASE}/`);

// d85b が d85a の投稿に 2 つ いいねし直す（付けた時だけ知らせが出るので、付いていれば外してから付ける）
async function likeTwice() {
  await b.goto(`${BASE}/u/d85a`, { waitUntil: "networkidle" });
  const btns = b.locator(".post-actions button[aria-pressed]");
  for (let i = 0; i < 2; i++) {
    const btn = btns.nth(i);
    if ((await btn.getAttribute("aria-pressed")) === "true") { await btn.click(); await b.waitForTimeout(800); }
    await btn.click();
    await b.waitForTimeout(800);
  }
}

const tree = async (page, selector) => {
  const cdp = await page.context().newCDPSession(page);
  const { result } = await cdp.send("Runtime.evaluate", { expression: `document.querySelector(${JSON.stringify(selector)})` });
  const { nodes } = await cdp.send("Accessibility.getPartialAXTree", { objectId: result.objectId, fetchRelatives: false });
  const n = nodes.find((x) => !x.ignored) ?? nodes[0];
  const props = Object.fromEntries((n.properties ?? []).map((p) => [p.name, p.value.value]));
  return `${n.role?.value} ${JSON.stringify(n.name?.value ?? "")}${n.description?.value ? ` 説明=${JSON.stringify(n.description.value)}` : ""}${props.invalid && props.invalid !== "false" ? " invalid" : ""}${props.pressed !== undefined ? ` pressed=${props.pressed}` : ""}`;
};

for (const scheme of ["light", "dark"]) {
  const A = await browser.newContext({ storageState: STATE, colorScheme: scheme, viewport: { width: 1280, height: 900 } });
  const a = await A.newPage();
  await a.goto(`${BASE}/`, { waitUntil: "networkidle" });
  await a.waitForTimeout(1000);
  await likeTwice();
  await a.locator(".badge").waitFor({ timeout: 10000 });
  const r = await axe(a);
  console.log(`# ${scheme} 知らせのバッジのあるホーム: violations ${r.violations.length} incomplete ${r.incomplete.length}`);
  for (const [kind, xs] of [["violation", r.violations], ["incomplete", r.incomplete]])
    for (const v of xs) console.log([scheme, "home-notice", kind, v.id, v.impact, v.tags, v.nodes.length, v.nodes.slice(0, 3).join(" | ")].join("\t"));
  if (scheme === "light") {
    console.log("\n# ツリー（直した後）");
    for (const [label, sel] of [["知らせ", ".notice-badge"], ["投稿の欄", 'textarea[name="body"]'], ["画像の欄", 'input[name="files"]'], ["要約の欄", 'input[name="question"]'], ["いいね", ".post-actions button[aria-pressed]"], ["本文へ飛ぶ", "a.skip"], ["見出し", "main h1"]])
      console.log(label, "\t", await tree(a, sel));
    await a.goto(`${BASE}/u/d85b`, { waitUntil: "networkidle" });
    console.log("画像のリンク", "\t", await tree(a, ".post-media a"));
    // 入力のエラー: 登録で短いパスワード（Go が fields.password を返す）
    const C = await browser.newContext();
    const c = await C.newPage();
    await c.goto(`${BASE}/register`, { waitUntil: "networkidle" });
    await c.fill('input[name="name"]', `d85x${Date.now() % 100000}`);
    await c.fill('input[name="displayName"]', "x");
    await c.fill('input[name="password"]', "short");
    await c.evaluate(() => document.querySelectorAll("input").forEach((i) => (i.required = false)));
    await c.click('button:has-text("登録する")');
    await c.locator("small.error, p.error").first().waitFor();
    console.log("登録のエラー", "\t", await c.locator("small.error, p.error").allInnerTexts());
    console.log("パスワードの欄", "\t", await tree(c, 'input[name="password"]'));
    await C.close();
    // 本文へ飛ぶ: 最初の Tab で出て、Enter の後の Tab で要約の欄へ
    await a.goto(`${BASE}/`, { waitUntil: "networkidle" });
    await a.keyboard.press("Tab");
    const skipVisible = await a.locator("a.skip").evaluate((e) => e.getBoundingClientRect().top >= 0);
    await a.keyboard.press("Enter");
    await a.keyboard.press("Tab");
    console.log("本文へ飛ぶ", "\t", `1回目の Tab で見える=${skipVisible}`, "Enter→Tab の行き先", await a.evaluate(() => document.activeElement?.getAttribute("name") ?? document.activeElement?.tagName));
  }
  await A.close();
}
await browser.close();
