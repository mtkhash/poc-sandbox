// day56 ステップ2: 切れた時。ブラウザ（Chromium）の本物の EventSource で、張り直し・取りこぼし・期限を見る。
//   node step2.mjs reconnect   … A: SSE_PING=0 の api で、edge の 60 秒で切れてから open し直すまで（2回）
//   node step2.mjs gap web|edge … B: web か edge を止めている間に3回いいね → 起こした後に届いた件数（LAB_SSE=nolastid と比べる）
//   node step2.mjs ping        … C: SSE_PING=25s で 150 秒開いたまま（Node の fetch で注釈も数える）
//   node step2.mjs expire [primed] … D: ACCESS_TTL=1m の api で、Go が閉じるまで・張り直し・その間のいいね
//   node step2.mjs likes       … E: いいねの PUT の時間（Go に直、200 回の中央値）
// ステップ7で LAB_SSE（nolastid）・LAB_NOTICE_NOTABLE・LAB_SSE_LOG を外した。これらを使うモード（gap の比べ・likes・Last-Event-ID のログ）は、ステップ2のコミット（5f03f58）に戻して流す。
import { execSync } from "node:child_process";
import { chromium } from "playwright";
import { GO, WEB, call, cookie, login, median, open, sleep } from "./lib.mjs";

const SNS = new URL("../../products/sns", import.meta.url).pathname;
const compose = (args) => execSync(`docker compose --profile web ${args}`, { cwd: SNS, stdio: "pipe" });
const mode = process.argv[2];
const t0 = Date.now();
const sec = (t) => ((t - t0) / 1000).toFixed(1);

const alice = await login("d56alice"); // 知らせを受ける人
const bob = await login("d56bob"); // いいねする人
const post = async () => (await call("POST", "/posts", { body: `day56 s2 ${Date.now()}` }, alice)).body.id;
const like = async (id, token = bob) => {
  await call("DELETE", `/posts/${id}/like`, undefined, token);
  return (await call("PUT", `/posts/${id}/like`, undefined, token)).status;
};

// browser は、画面でログインした Chromium で EventSource を開き、open・error・届いた件を window.log に積む
async function browser(name = "d56alice") {
  const b = await chromium.launch();
  const page = await b.newPage();
  await page.goto(`${WEB}/login`);
  await page.fill('input[name="name"]', name);
  await page.fill('input[name="password"]', `${name}-password-day56-xyz`);
  await page.click('button:has-text("ログイン")');
  await page.waitForURL(`${WEB}/`);
  await page.evaluate(() => {
    window.log = [];
    const es = new EventSource("/api/events");
    window.es = es;
    es.onopen = () => window.log.push({ kind: "open", at: Date.now() });
    es.onerror = () => window.log.push({ kind: "error", at: Date.now(), readyState: es.readyState });
    es.addEventListener("like", (e) => window.log.push({ kind: "like", at: Date.now(), id: e.lastEventId, data: e.data }));
  });
  const log = () => page.evaluate(() => window.log);
  const waitFor = async (pred, ms) => {
    const end = Date.now() + ms;
    while (Date.now() < end) {
      const l = await log();
      const hit = pred(l);
      if (hit) return hit;
      await sleep(100);
    }
    return null;
  };
  return { b, page, log, waitFor, state: () => page.evaluate(() => window.es.readyState) };
}
const show = (l) => l.map((e) => `${sec(e.at)}s ${e.kind}${e.id !== undefined ? ` id=${e.id}` : ""}${e.readyState !== undefined ? ` rs=${e.readyState}` : ""}`).join("\n  ");

if (mode === "reconnect") {
  const br = await browser();
  const opens = (l) => l.filter((e) => e.kind === "open");
  await br.waitFor((l) => opens(l).length >= 3 && l, 200_000);
  const l = await br.log();
  console.log("A: 記録\n  " + show(l));
  const errs = l.filter((e) => e.kind === "error");
  const os = opens(l);
  for (let i = 0; i < errs.length && i + 1 < os.length; i++)
    console.log(`A: ${i + 1}回目 open→error ${((errs[i].at - os[i].at) / 1000).toFixed(1)} 秒、error→open ${((os[i + 1].at - errs[i].at) / 1000).toFixed(2)} 秒`);
  await br.b.close();
} else if (mode === "gap") {
  const what = process.argv[3]; // web か edge
  const br = await browser();
  await br.waitFor((l) => l.find((e) => e.kind === "open"), 10_000);
  const p0 = await post();
  await like(p0); // 1件受けて、Last-Event-ID を持たせる
  const first = await br.waitFor((l) => l.find((e) => e.kind === "like"), 5000);
  console.log(`B(${what}): 止める前に受けた id=${first?.id}`);
  compose(`stop ${what}`);
  const posts = [await post(), await post(), await post()];
  for (const p of posts) console.log(`B(${what}): 止めている間のいいね ${await like(p)}`);
  await sleep(5000);
  console.log(`B(${what}): 止めて5秒の readyState=${await br.state()}`);
  compose(`start ${what}`);
  const tStart = Date.now();
  await br.waitFor((l) => l.filter((e) => e.kind === "like").length >= 4 && l, 30_000);
  const l = await br.log();
  const after = l.filter((e) => e.kind === "like" && e.at >= tStart);
  console.log(`B(${what}): 起こした後に届いた ${after.length}/3 件 ids=[${after.map((e) => e.id).join(",")}]、readyState=${await br.state()}`);
  console.log("B: 記録\n  " + show(l));
  await br.b.close();
} else if (mode === "ping") {
  const ck = await cookie("d56alice");
  let pings = 0, bytes = 0, pingBytes = 0;
  const times = [];
  const tOpen = performance.now();
  const s = await open(`${WEB}/api/events`, { Cookie: ck }, (at, text) => {
    bytes += Buffer.byteLength(text);
    const n = text.split(": ping\n\n").length - 1;
    pings += n;
    pingBytes += n * Buffer.byteLength(": ping\n\n");
    for (let i = 0; i < n; i++) times.push(((at - tOpen) / 1000).toFixed(1));
  });
  const r = await Promise.race([s.closed, sleep(150_000).then(() => ({ how: "150 秒まで続いた" }))]);
  s.close();
  console.log(`C: ${r.how}${r.at ? ` ${(r.at / 1000).toFixed(1)} 秒` : ""}・ping ${pings} 回・1回 ${Buffer.byteLength(": ping\n\n")} バイト・ping の合計 ${pingBytes}・受けた合計 ${bytes} バイト・ping の時刻 [${times.join(", ")}] 秒`);
} else if (mode === "expire") {
  const br = await browser();
  const firstOpen = await br.waitFor((l) => l.find((e) => e.kind === "open"), 10_000);
  const p = await post();
  if (process.argv[3] === "primed") {
    // 先に1件受けて、ブラウザに番号（Last-Event-ID）を持たせておく
    await like(await post());
    console.log(`D: 先に受けた id=${(await br.waitFor((l) => l.find((e) => e.kind === "like"), 5000))?.id}`);
  }
  const err = await br.waitFor((l) => l.find((e) => e.kind === "error"), 130_000);
  console.log(`D: open→error（Go が閉じた）${((err.at - firstOpen.at) / 1000).toFixed(1)} 秒`);
  const st = await like(p, await login("d56bob")); // 閉じた直後・張り直す前にいいね
  console.log(`D: 閉じた直後のいいね ${st}（error から ${((Date.now() - err.at) / 1000).toFixed(2)} 秒）`);
  const got = await br.waitFor((l) => l.find((e) => e.kind === "like" && e.at > err.at) && l, 30_000);
  const l = await br.log();
  const opens = l.filter((e) => e.kind === "open");
  console.log(`D: 張り直しの open ${opens.length >= 2 ? `error から ${((opens[1].at - err.at) / 1000).toFixed(2)} 秒` : "なし"}・いいねが届いた ${got ? "はい" : "いいえ"}`);
  console.log("D: 記録\n  " + show(l));
  await br.b.close();
} else if (mode === "likes") {
  const p = await post();
  const ms = [];
  for (let i = 0; i < 220; i++) {
    await call("DELETE", `/posts/${p}/like`, undefined, bob);
    const a = performance.now();
    const r = await call("PUT", `/posts/${p}/like`, undefined, bob);
    if (r.status !== 204) throw new Error(`PUT ${r.status}`);
    if (i >= 20) ms.push(performance.now() - a); // 始めの 20 回は温め
  }
  const sorted = [...ms].sort((x, y) => x - y);
  console.log(`E: PUT 200 回 中央値 ${median(ms).toFixed(2)}ms・p90 ${sorted[Math.floor(ms.length * 0.9)].toFixed(2)}ms`);
}
process.exit(0);
