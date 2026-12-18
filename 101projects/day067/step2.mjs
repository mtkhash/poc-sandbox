// day67 ステップ2: 要約を少しずつ返す。同じ問いを、まとめて返す（Go 直）・流す（Go 直）・流す（edge → BFF → Go）で呼び、
// 押してから「応答の見出し」「最初の文字」「終わり」までの時間を測る。
// node day067/step2.mjs [名札]   … RUNS（既定 5）回ずつ。QUESTION="" で問いなし（道具なしの要約）。out/step2-<名札>.json に生の値
// 種は step1.mjs seed のもの（alice）。web も起動しておく（docker compose --profile web up -d）
import { mkdirSync, writeFileSync } from "node:fs";
import { chromium } from "playwright";

const GO = "http://127.0.0.1:8101";
const WEB = "http://localhost:8100";
const RUNS = Number(process.env.RUNS ?? 5);
const QUESTION = process.env.QUESTION ?? "ラーメン屋について、みんな何て言ってる？";
const ONLY = process.env.ONLY?.split(","); // 道を絞る（json,go,edge）
const label = process.argv[2] ?? "run";
const cred = { name: "alice", password: "password-day67-alice" };
const body = JSON.stringify(QUESTION ? { question: QUESTION } : {});

async function token() {
  const r = await fetch(`${GO}/tokens`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(cred) });
  return (await r.json()).accessToken;
}

// 画面からログインして、BFF の Cookie を取る（day56 の lab と同じ）
async function cookie() {
  const browser = await chromium.launch();
  const page = await browser.newPage();
  await page.goto(`${WEB}/login`);
  await page.fill('input[name="name"]', cred.name);
  await page.fill('input[name="password"]', cred.password);
  await page.click('button:has-text("ログイン")');
  await page.waitForURL(`${WEB}/`);
  const c = await page.context().cookies();
  await browser.close();
  return c.map((x) => `${x.name}=${x.value}`).join("; ");
}

// SSE を読み、件ごとの時刻を残す
async function streamed(url, headers) {
  const t0 = performance.now();
  const r = await fetch(url, { method: "POST", headers: { "content-type": "application/json", accept: "text/event-stream", ...headers }, body });
  const res = { status: r.status, headersMs: Math.round(performance.now() - t0), firstMs: null, doneMs: null, deltas: 0, chunks: 0, text: "", accel: r.headers.get("x-accel-buffering"), encoding: r.headers.get("content-encoding") };
  if (!r.ok) return { ...res, error: await r.text() };
  const reader = r.body.pipeThrough(new TextDecoderStream()).getReader();
  let buf = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    res.chunks++;
    buf += value;
    let i;
    while ((i = buf.indexOf("\n\n")) >= 0) {
      const block = buf.slice(0, i);
      buf = buf.slice(i + 2);
      const event = /^event: (.*)$/m.exec(block)?.[1];
      const data = /^data: (.*)$/m.exec(block)?.[1];
      if (!event) continue;
      const d = JSON.parse(data);
      const at = Math.round(performance.now() - t0);
      if (event === "delta") {
        res.deltas++;
        res.text += d.text;
        res.firstMs ??= at;
      } else if (event === "done") {
        res.doneMs = at;
        res.same = d.summary === res.text; // delta をつないだものが全文と同じか
        res.postIds = d.postIds.length;
      } else if (event === "error") {
        res.doneMs = at;
        res.error = d.detail;
      }
    }
  }
  return res;
}

async function whole(t) {
  const t0 = performance.now();
  const r = await fetch(`${GO}/timeline/summary`, { method: "POST", headers: { "content-type": "application/json", authorization: `Bearer ${t}` }, body });
  const j = await r.json();
  const ms = Math.round(performance.now() - t0);
  return { status: r.status, headersMs: ms, firstMs: ms, doneMs: ms, text: j.summary ?? j.detail };
}

const t = await token();
const c = !ONLY || ONLY.includes("edge") ? await cookie() : null;
const rows = [];
for (let i = 0; i < RUNS; i++) {
  // 道を交互に回す（時間帯の混み具合の差を均す）
  if (!ONLY || ONLY.includes("json")) rows.push({ path: "json", ...(await whole(t)) });
  if (!ONLY || ONLY.includes("go")) rows.push({ path: "go", ...(await streamed(`${GO}/timeline/summary/stream`, { authorization: `Bearer ${t}` })) });
  if (c) rows.push({ path: "edge", ...(await streamed(`${WEB}/api/summary`, { cookie: c, origin: WEB })) });
}
mkdirSync(new URL("./out/", import.meta.url), { recursive: true });
writeFileSync(new URL(`./out/step2-${label}.json`, import.meta.url), JSON.stringify(rows, null, 1));
const med = (a) => {
  const s = a.filter((x) => x != null).sort((x, y) => x - y);
  return s.length ? s[Math.floor((s.length - 1) / 2)] : "-";
};
console.log(`| ${label} | 回 | 見出し | 最初の字 | 終わり | delta の数 | 塊の数 | 全文と同じ |`);
for (const p of ["json", "go", "edge"]) {
  const r = rows.filter((x) => x.path === p);
  if (!r.length) continue;
  console.log(`| ${p} | ${r.length} | ${med(r.map((x) => x.headersMs))} | ${med(r.map((x) => x.firstMs))} | ${med(r.map((x) => x.doneMs))} | ${med(r.map((x) => x.deltas))} | ${med(r.map((x) => x.chunks))} | ${r.map((x) => x.same ?? "-").join(",")} |`);
}
for (const r of rows) if (r.status !== 200 || r.error) console.log("失敗:", r.path, r.status, r.error);
