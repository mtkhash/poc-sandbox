// ステップ6: 320px と 1280px の幅で、ページの横の幅・はみ出した要素・押す所の大きさ（24px 未満）を測る
import { BASE, STATE, launch } from "./lib.mjs";

const browser = await launch();
const pages = [["login", "/login", false], ["home", "/", true], ["profile-b", "/u/d85b", true], ["settings", "/settings", true]];
for (const width of [1280, 320]) {
  for (const [name, path, login] of pages) {
    const ctx = await browser.newContext({ storageState: login ? STATE : undefined, viewport: { width, height: width === 320 ? 640 : 800 } });
    const page = await ctx.newPage();
    await page.goto(BASE + path, { waitUntil: "networkidle" });
    const r = await page.evaluate(() => {
      const W = document.documentElement.clientWidth;
      const header = Math.round(document.querySelector(".top").getBoundingClientRect().height);
      const label = (e) => `${e.tagName.toLowerCase()}${e.className && typeof e.className === "string" ? "." + e.className.split(" ")[0] : ""}「${(e.textContent ?? "").trim().slice(0, 12)}」`;
      // はみ出した要素のうち、子がはみ出していない物（いちばん内側）
      const over = [...document.querySelectorAll("body *")].filter((e) => e.getBoundingClientRect().right > W + 1 && ![...e.children].some((c) => c.getBoundingClientRect().right > W + 1));
      const small = [...document.querySelectorAll("a[href], button, input, textarea")]
        .filter((e) => !e.closest("p") && e.offsetParent !== null && !e.classList.contains("skip"))
        // チェックボックスは、包んだ label の行も押せる所なので、label の大きさも出す
        .map((e) => (e.type === "checkbox" && e.closest("label") ? e.closest("label") : e))
        .map((e) => ({ e, r: e.getBoundingClientRect() }))
        .filter(({ r }) => r.width < 24 || r.height < 24)
        .map(({ e, r }) => `${label(e)} ${Math.round(r.width)}×${Math.round(r.height)}`);
      return { header, W, scrollWidth: document.documentElement.scrollWidth, over: over.slice(0, 6).map((e) => `${label(e)} right=${Math.round(e.getBoundingClientRect().right)}`), overCount: over.length, small };
    });
    console.log([width, name, `幅 ${r.W}`, `帯 ${r.header}px`, `scrollWidth ${r.scrollWidth}`, r.scrollWidth > r.W ? "はみ出す" : "収まる", `はみ出し ${r.overCount}: ${r.over.join(" / ")}`, `24px 未満: ${r.small.join(" / ") || "なし"}`].join("\t"));
    if (width === 320) await page.screenshot({ path: `step6-${name}-320${process.env.SUFFIX ?? ""}.png` });
    await ctx.close();
  }
}
await browser.close();
