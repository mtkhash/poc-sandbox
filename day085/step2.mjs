// ステップ2: キーボードだけで、ホームの Tab の止まる所・フォーカスの印・投稿の後の行き先・いいねを確かめる
import { BASE, STATE, launch } from "./lib.mjs";

const browser = await launch();
const ctx = await browser.newContext({ storageState: STATE, viewport: { width: 1280, height: 900 } });
const page = await ctx.newPage();
await page.goto(`${BASE}/`, { waitUntil: "networkidle" });

// 今フォーカスのある要素の、種類・名前（見える文字か aria-label）・位置
const here = () => page.evaluate(() => {
  const e = document.activeElement;
  if (!e || e === document.body) return { tag: "body", name: "", box: null };
  const r = e.getBoundingClientRect();
  const name = e.getAttribute("aria-label") ?? (e.labels?.[0]?.textContent || e.placeholder || e.textContent || e.type || "").trim().slice(0, 30);
  const st = getComputedStyle(e);
  return { tag: e.tagName.toLowerCase() + (e.tagName === "INPUT" ? `[${e.type}]` : ""), name, box: { x: r.x + scrollX, y: r.y + scrollY, width: r.width, height: r.height }, cls: e.className, outline: `${st.outlineStyle} ${st.outlineWidth} ${st.outlineColor}` };
});
const clip = (b) => ({ x: Math.max(0, b.x - 4), y: Math.max(0, b.y - 4), width: b.width + 8, height: b.height + 8 });

// 1) 止まる所を Tab で一巡し、各所の印の有無を、フォーカスの前と後の画素で比べる
const stops = [];
for (let i = 0; i < 80; i++) {
  await page.keyboard.press("Tab");
  const h = await here();
  if (h.tag === "body" || (stops.length && stops[0].box && h.box && h.box.x === stops[0].box.x && h.box.y === stops[0].box.y && h.name === stops[0].name)) break;
  h.shot = h.box ? await page.screenshot({ clip: clip(h.box), fullPage: true }) : null;
  stops.push(h);
}
await page.evaluate(() => document.activeElement?.blur());
await page.mouse.click(1, 1);
for (const [i, s] of stops.entries()) {
  const before = s.box ? await page.screenshot({ clip: clip(s.box), fullPage: true }) : null;
  s.ringVisible = before && s.shot ? !before.equals(s.shot) : null;
}
console.log("# stops", stops.length);
for (const [i, s] of stops.entries()) console.log([i + 1, s.tag, s.name.replace(/\s+/g, " "), s.cls, s.outline, s.ringVisible ? "見える" : "見えない"].join("\t"));

// 2) Tab だけで投稿する
await page.goto(`${BASE}/`, { waitUntil: "networkidle" });
const body = `キーボードだけの投稿 ${Date.now()}`;
let n = 0;
while ((await here()).tag !== "textarea" && n < 50) { await page.keyboard.press("Tab"); n++; }
console.log("# 投稿の欄まで Tab", n);
await page.keyboard.type(body);
while ((await here()).name !== "投稿する" && n < 60) { await page.keyboard.press("Tab"); n++; }
console.log("# 投稿するまで Tab", n);
await page.keyboard.press("Enter");
await page.locator(".post-body", { hasText: body }).waitFor();
await page.waitForTimeout(500);
console.log("# 投稿の直後のフォーカス", JSON.stringify(await here()));
await page.keyboard.press("Tab");
const next = await here();
console.log("# その後の Tab", next.tag, next.name, next.cls);

// 3) 続けて、いま作った投稿のいいねまで Tab で進み、Space で押す
let m = 0;
while (!(await here()).name.startsWith("♥") && m < 20) { await page.keyboard.press("Tab"); m++; }
const pressed = () => page.evaluate(() => document.activeElement?.getAttribute("aria-pressed"));
console.log("# いいねまで さらに Tab", m, "押す前", await pressed());
await page.keyboard.press("Space");
await page.waitForTimeout(1500);
console.log("# 押した後", JSON.stringify(await here()), "aria-pressed", await pressed());
await browser.close();
