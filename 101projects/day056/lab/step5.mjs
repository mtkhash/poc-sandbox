// day56 ステップ5: Next.js を2台にした時の作り置き。ログインしていない人のプロフィール（/u/<name>、lib/public.ts の publicProfile）を読む。
//   node step5.mjs stale [until]  … 表示名を Go に直で変え、直後に edge 経由で 10 回読む（3回）。until で、全部が新しくなるまでの秒数も
//   node step5.mjs timing         … 同じ画面を 100 回（作り置きから出る時間）
//   node step5.mjs keys           … Redis に入ったキーの数と大きさ
//   node step5.mjs redisdown      … Redis を止めて 100 回、戻して作り置きが効くまで
//   node step5.mjs action         … ログインした画面からいいね（Server Action）を 10 回
//   node step5.mjs sse            … EventSource を開いたまま、その接続の台を止める
// ステップ7で LAB_PUBLIC_REVALIDATE を外した。stale の全部が新しくなるまで（revalidate を縮める）は、ステップ5のコミット（2a86620）に戻して流す。
import { execSync } from "node:child_process";
import { chromium } from "playwright";
import { GO, WEB, call, login, median, sleep } from "./lib.mjs";

const SNS = new URL("../../products/sns/", import.meta.url).pathname;
const dc = (args) => execSync(`docker compose ${args}`, { cwd: SNS, encoding: "utf8" });
const NAME = "d56prof";
const mode = process.argv[2];

// edge のログから、ある時刻より後の行の upstream を、パスごとに順に取り出す
function upstreams(since, path) {
  const out = dc(`logs --no-log-prefix --since ${since} edge`);
  const hosts = { "": "?" };
  return out
    .split("\n")
    .filter((l) => l.includes(`"GET ${path} `) || l.includes(`"POST ${path} `))
    .map((l) => {
      const ip = /upstream=([0-9.]+)/.exec(l)?.[1] ?? "?";
      return (hosts[ip] ??= ip);
    });
}
// コンテナの IP → 名前
function names() {
  const m = {};
  for (const svc of ["web", "web2"]) {
    try {
      const id = dc(`ps -q ${svc}`).trim();
      if (!id) continue;
      const ip = execSync(`docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' ${id}`, { encoding: "utf8" }).trim();
      m[ip] = svc;
    } catch {}
  }
  return m;
}
const isoNow = () => new Date().toISOString();

async function page(path = `/u/${NAME}`) {
  const t0 = performance.now();
  try {
    const res = await fetch(WEB + path);
    const html = await res.text();
    return { status: res.status, ms: performance.now() - t0, h1: /<h1>([^<]*)/.exec(html)?.[1]?.trim() };
  } catch (e) {
    return { status: e.name, ms: performance.now() - t0 };
  }
}

const token = await login(NAME);

if (mode === "stale") {
  const ipName = names();
  for (let round = 1; round <= 3; round++) {
    for (let i = 0; i < 10; i++) await page(); // 2台とも今の表示名を作り置きする
    const name = `d56 ${round}-${Date.now() % 100000}`;
    const r = await call("PATCH", "/me", { displayName: name }, token);
    await sleep(300); // Go の知らせは待たずに送られる
    const since = isoNow();
    const got = [];
    for (let i = 0; i < 10; i++) got.push(await page());
    await sleep(500);
    const ups = upstreams(since, `/u/${NAME}`).map((ip) => ipName[ip] ?? ip);
    console.log(`回 ${round}: PATCH ${r.status}。新しい表示名 ${got.filter((g) => g.h1 === name).length}/10・各回 ${got.map((g, i) => `${ups[i] ?? "?"}:${g.h1 === name ? "新" : "古"}`).join(" ")}`);
    if (process.argv[3] === "until") {
      const t0 = performance.now();
      for (;;) {
        const b = [];
        for (let i = 0; i < 4; i++) b.push(await page());
        if (b.every((g) => g.h1 === name)) break;
        if (performance.now() - t0 > 400_000) break;
        await sleep(1000);
      }
      console.log(`  全部が新しくなるまで ${((performance.now() - t0) / 1000).toFixed(1)} 秒（PATCH から +0.3 秒と 10 回の読み）`);
    }
  }
}

if (mode === "timing") {
  for (let i = 0; i < 10; i++) await page();
  const ms = [];
  let fail = 0;
  for (let i = 0; i < 100; i++) {
    const g = await page();
    if (g.status !== 200) fail++;
    else ms.push(g.ms);
  }
  console.log(`100 回: 中央値 ${median(ms).toFixed(1)}ms・最大 ${Math.max(...ms).toFixed(1)}ms・失敗 ${fail}`);
}

if (mode === "keys") {
  const keys = dc(`exec -T redis redis-cli --scan --pattern 'sns:*'`).trim().split("\n").filter(Boolean);
  const cache = keys.filter((k) => k.startsWith("sns:cache:"));
  const tags = keys.filter((k) => k.startsWith("sns:tag:"));
  const sizes = cache.map((k) => Number(dc(`exec -T redis redis-cli STRLEN '${k}'`).trim()));
  const mem = cache.map((k) => Number(dc(`exec -T redis redis-cli MEMORY USAGE '${k}'`).trim()));
  console.log(`作り置き ${cache.length} 個・文字の長さ ${sizes.join(",")}・MEMORY USAGE ${mem.join(",")}`);
  console.log(`札 ${tags.length} 個: ${tags.join(" ")}`);
  for (const k of cache.slice(0, 3)) console.log(`  キーの例: ${k.slice(0, 160)}${k.length > 160 ? "…" : ""}（${k.length} 文字）`);
}

if (mode === "redisdown") {
  const run = async (n) => {
    const ms = [];
    let fail = 0;
    for (let i = 0; i < n; i++) {
      const g = await page();
      if (g.status !== 200 || !g.h1) fail++;
      else ms.push(g.ms);
    }
    return `中央値 ${median(ms).toFixed(1)}ms・最大 ${Math.max(...ms).toFixed(1)}ms・失敗 ${fail}/${n}`;
  };
  for (let i = 0; i < 10; i++) await page();
  console.log(`Redis あり: ${await run(100)}`);
  dc("stop redis");
  const first = await page();
  console.log(`止めた直後の1回目: ${first.status} ${first.ms.toFixed(1)}ms 表示名=${first.h1}`);
  console.log(`止めている間: ${await run(100)}`);
  dc("start redis");
  const t0 = performance.now();
  const seq = [];
  for (let i = 0; i < 40; i++) {
    const g = await page();
    let size = "?";
    try {
      size = dc("exec -T redis redis-cli DBSIZE").trim();
    } catch {}
    seq.push(`${((performance.now() - t0) / 1000).toFixed(1)}s:${g.status}/${g.ms.toFixed(0)}ms/db${size}`);
    await sleep(100);
  }
  console.log(`戻した後（起動の後 0.1 秒ごと）: ${seq.join(" ")}`);
  console.log(`戻した後の 100 回: ${await run(100)}`);
}

if (mode === "action") {
  const author = await login("d56author");
  const { body: p } = await call("POST", "/posts", { body: `day56 step5 ${Date.now()}` }, author);
  await login("d56liker");
  const browser = await chromium.launch();
  const pg = await browser.newPage();
  await pg.goto(`${WEB}/login`);
  await pg.fill('input[name="name"]', "d56liker");
  await pg.fill('input[name="password"]', "d56liker-password-day56-xyz");
  await pg.click('button:has-text("ログイン")');
  await pg.waitForURL(`${WEB}/`);
  const ipName = names();
  const errors = [];
  pg.on("console", (m) => m.type() === "error" && errors.push(m.text()));
  pg.on("pageerror", (e) => errors.push(e.message));
  const results = [];
  pg.on("response", (res) => {
    if (res.request().method() === "POST" && res.request().headers()["next-action"]) results.push(res.status());
  });
  await pg.goto(`${WEB}/u/d56author`);
  const since = isoNow();
  for (let i = 0; i < 10; i++) {
    const btn = pg.locator("li.post", { hasText: p.body }).locator("form button").first();
    const before = await btn.getAttribute("aria-pressed");
    await btn.click();
    await pg.waitForFunction(
      ([sel, b]) => [...document.querySelectorAll("li.post")].find((li) => li.textContent.includes(sel))?.querySelector("form button")?.getAttribute("aria-pressed") !== b,
      [p.body, before],
      { timeout: 5000 },
    ).catch(() => errors.push(`${i + 1} 回目: 押した後に表示が変わらなかった`));
  }
  await sleep(500);
  const ups = upstreams(since, `/u/d56author`).map((ip) => ipName[ip] ?? ip);
  const { body: after } = await call("GET", `/posts/${p.id}`, undefined, author);
  console.log(`Server Action の応答 ${results.join(",")}（${results.length} 回）・答えた台 ${ups.join(",")}・最後のいいねの数 ${after?.likes?.count}（偶数回なので 0 のはず）`);
  console.log(`エラー: ${errors.length ? errors.join(" | ") : "なし"}`);
  await browser.close();
}

if (mode === "sse") {
  const author = await login("d56author");
  const liker = await login("d56liker");
  const browser = await chromium.launch();
  const pg = await browser.newPage();
  await pg.goto(`${WEB}/login`);
  await pg.fill('input[name="name"]', "d56author");
  await pg.fill('input[name="password"]', "d56author-password-day56-xyz");
  await pg.click('button:has-text("ログイン")');
  await pg.waitForURL(`${WEB}/`);
  await pg.evaluate(() => {
    window.log = [];
    window.t0 = performance.now();
    const es = new EventSource("/api/events");
    es.onopen = () => log.push({ at: (performance.now() - t0) / 1000, what: "open" });
    es.onerror = () => log.push({ at: (performance.now() - t0) / 1000, what: "error", rs: es.readyState });
    es.addEventListener("like", (e) => log.push({ at: (performance.now() - t0) / 1000, what: "like", id: e.lastEventId }));
  });
  await pg.waitForFunction(() => log.some((l) => l.what === "open"));
  const now = () => pg.evaluate(() => (performance.now() - window.t0) / 1000);
  const errors = () => pg.evaluate(() => log.filter((l) => l.what === "error").length);
  const p = await call("POST", "/posts", { body: `day56 step5 sse ${Date.now()}` }, author);
  const before = await call("PUT", `/posts/${p.body.id}/like`, undefined, liker); // 止める前の1件（番号を受けておく）
  await sleep(1000);
  // 開いたままの応答は閉じるまで edge のログに出ず、各台は Go へのつながりを使い回して持つので、中継している台を外からは決めにくい。
  // web2 を止めて 3 秒で error が来なければ、接続は web にあった
  const marks = [];
  let svc = "web2";
  marks.push(`${(await now()).toFixed(1)} stop web2`);
  dc("stop web2");
  await sleep(3000);
  if ((await errors()) === 0) {
    dc("start web2");
    marks.push(`${(await now()).toFixed(1)} web2 には無かった・start web2・stop web`);
    svc = "web";
    dc("stop web");
  }
  marks.push(`${(await now()).toFixed(1)} ${svc} が止まった`);
  const off = await call("DELETE", `/posts/${p.body.id}/like`, undefined, liker);
  const on = await call("PUT", `/posts/${p.body.id}/like`, undefined, liker); // 止めた間の1件
  marks.push(`${(await now()).toFixed(1)} 止めた間のいいね（外す ${off.status}・付ける ${on.status}）`);
  await sleep(8000);
  const log = await pg.evaluate(() => log);
  console.log(`投稿 ${p.status}・止める前のいいね ${before.status}・接続の台 ${svc}`);
  console.log(`操作: ${marks.join(", ")}`);
  console.log(`記録: ${log.map((l) => `${l.at.toFixed(1)} ${l.what}${l.id ? "=" + l.id : ""}${l.rs !== undefined ? " rs=" + l.rs : ""}`).join(", ")}`);
  dc(`start ${svc}`);
  await browser.close();
}
process.exit(0);
