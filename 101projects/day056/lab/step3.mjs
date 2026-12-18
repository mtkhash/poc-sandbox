// day56 ステップ3: WebSocket と SSE を比べる。
//   node step3.mjs upgrade      … A: edge 経由で /ws を開く（Upgrade のヘッダーを付けない edge と付けた edge で流す）
//   node step3.mjs latency      … B: いいねの PUT から届くまで（WS・SSE とも edge 経由、30 回）
//   node step3.mjs bytes        … C: 知らせ1件で線の上を流れたバイト数（生の TCP で数える）
//   node step3.mjs mem go|bff N … D: 接続 N 本を開く前後のコンテナのメモリ（go = Go に直の SSE と WS、bff = edge → BFF の SSE）
//   node step3.mjs tabs         … E: 同じブラウザの 7 つのタブで SSE・WS
//   node step3.mjs ticket       … F: 切符の使い回し・31 秒後・別のオリジン
// ステップ7で WebSocket（/ws・切符・edge の /ws）を外したので、このスクリプトは動かない。ステップ3のコミット（61df948）に戻して流す。
import { execSync } from "node:child_process";
import http from "node:http";
import net from "node:net";
import { chromium } from "playwright";
import { GO, WEB, call, cookie, login, median, open, sleep } from "./lib.mjs";

const mode = process.argv[2];
const alice = await login("d56alice");
const bob = await login("d56bob");
const post = async () => (await call("POST", "/posts", { body: `day56 s3 ${Date.now()}` }, alice)).body.id;
const like = async (id) => {
  await call("DELETE", `/posts/${id}/like`, undefined, bob);
  return call("PUT", `/posts/${id}/like`, undefined, bob);
};
const goTicket = async (token = alice) => (await call("POST", "/events/tickets", undefined, token)).body.ticket;
async function bffTicket(c) {
  const r = await fetch(`${WEB}/api/events/ticket`, { method: "POST", headers: { Cookie: c } });
  return { status: r.status, ticket: r.status === 201 || r.status === 200 ? (await r.json()).ticket : null };
}

// upgrade は、生の HTTP で Upgrade を頼み、101 か、返った状態と本文を返す
function upgrade(url, headers = {}) {
  return new Promise((resolve) => {
    const u = new URL(url);
    const req = http.request({
      host: u.hostname, port: u.port, path: u.pathname + u.search,
      headers: { Connection: "Upgrade", Upgrade: "websocket", "Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "dGhlIHNhbXBsZSBub25jZQ==", ...headers },
    });
    req.on("upgrade", (res, sock) => { sock.destroy(); resolve({ status: res.statusCode }); });
    req.on("response", (res) => { let b = ""; res.on("data", (d) => (b += d)); res.on("end", () => resolve({ status: res.statusCode, body: b.slice(0, 200) })); });
    req.on("error", (e) => resolve({ status: "error", body: e.message }));
    req.end();
  });
}

function ws(url) {
  return new Promise((resolve, reject) => {
    const s = new WebSocket(url);
    s.onopen = () => resolve(s);
    s.onerror = (e) => reject(new Error(e.message ?? "ws error"));
  });
}

if (mode === "upgrade") {
  const c = await cookie("d56alice");
  const t = await bffTicket(c);
  console.log(`A: 切符 ${t.status}`);
  console.log("A: edge 経由 /ws", JSON.stringify(await upgrade(`${WEB}/ws?ticket=${t.ticket}`, { Origin: WEB })));
  try {
    const t2 = await bffTicket(c);
    const s = await ws(`${WEB.replace("http", "ws")}/ws?ticket=${t2.ticket}`);
    console.log("A: Node の WebSocket で open");
    s.close();
  } catch (e) {
    console.log("A: Node の WebSocket", e.message);
  }
} else if (mode === "latency") {
  const c = await cookie("d56alice");
  const p = await post();
  const n = 30;
  // WS
  const t = await bffTicket(c);
  const s = await ws(`${WEB.replace("http", "ws")}/ws?ticket=${t.ticket}`);
  let waiting = null;
  s.onmessage = (m) => {
    const at = performance.now();
    if (waiting && JSON.parse(m.data).type === "like") { waiting.resolve(at - waiting.t0); waiting = null; }
  };
  const wsMs = [];
  for (let i = 0; i < n; i++) {
    await call("DELETE", `/posts/${p}/like`, undefined, bob);
    const got = new Promise((r) => (waiting = { t0: performance.now(), resolve: r }));
    await call("PUT", `/posts/${p}/like`, undefined, bob);
    const r = await Promise.race([got, sleep(2000).then(() => null)]);
    if (r !== null) wsMs.push(r);
  }
  s.close();
  // SSE
  let w2 = null;
  const sse = await open(`${WEB}/api/events`, { Cookie: c }, (at, text) => {
    if (w2 && text.includes("event: like")) { w2.resolve(at - w2.t0); w2 = null; }
  });
  await sleep(300);
  const sseMs = [];
  for (let i = 0; i < n; i++) {
    await call("DELETE", `/posts/${p}/like`, undefined, bob);
    const got = new Promise((r) => (w2 = { t0: performance.now(), resolve: r }));
    await call("PUT", `/posts/${p}/like`, undefined, bob);
    const r = await Promise.race([got, sleep(2000).then(() => null)]);
    if (r !== null) sseMs.push(r);
  }
  sse.close();
  const f = (a) => `中央値 ${median(a).toFixed(1)}ms・最大 ${Math.max(...a).toFixed(1)}ms・届いた ${a.length}/${n}`;
  console.log(`B: WS（edge 経由） ${f(wsMs)}\n   各回 ${wsMs.map((x) => x.toFixed(1)).join(" ")}`);
  console.log(`B: SSE（edge 経由） ${f(sseMs)}\n   各回 ${sseMs.map((x) => x.toFixed(1)).join(" ")}`);
} else if (mode === "bytes") {
  const c = await cookie("d56alice");
  const p = await post();
  // raw は、生の TCP でリクエストを書き、受けたバイトを全部ためる
  const raw = (req) => new Promise((resolve) => {
    const sock = net.connect(8100, "127.0.0.1", () => sock.write(req));
    const got = [];
    sock.on("data", (d) => got.push(d));
    resolve({ sock, bytes: () => Buffer.concat(got) });
  });
  const measure = async (name, req) => {
    const r = await raw(req);
    await sleep(1500);
    const before = r.bytes().length;
    await like(p);
    await sleep(1000);
    const all = r.bytes();
    const one = all.subarray(before);
    r.sock.destroy();
    console.log(`C: ${name}: 開くまで ${before} バイト・知らせ1件 ${one.length} バイト`);
    console.log(`   1件の中身: ${JSON.stringify(one.toString("latin1"))}`);
    console.log(`   開くまでの中身: ${JSON.stringify(all.subarray(0, before).toString("latin1"))}`);
  };
  await measure("SSE（edge → BFF → Go）", `GET /api/events HTTP/1.1\r\nHost: localhost:8100\r\nAccept: text/event-stream\r\nCookie: ${c}\r\n\r\n`);
  const t = await bffTicket(c);
  await measure("WS（edge → Go）", `GET /ws?ticket=${t.ticket} HTTP/1.1\r\nHost: localhost:8100\r\nOrigin: ${WEB}\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n`);
} else if (mode === "mem") {
  const where = process.argv[3];
  const N = Number(process.argv[4] ?? 2000);
  const mem = (name) => execSync(`docker stats --no-stream --format '{{.MemUsage}}' ${name}`).toString().trim();
  const settle = async () => { await sleep(5000); };
  async function round(kind) {
    const box = where === "go" ? "sns-api-1" : "sns-web-1";
    // 閉じても Go・Node は OS にすぐメモリを返さず、docker stats の値が下がらなかったので、回ごとに起動し直す
    execSync(`docker compose --profile web restart ${where === "go" ? "api" : "web"}`, { cwd: new URL("../../products/sns", import.meta.url).pathname, stdio: "pipe" });
    for (let i = 0; i < 60; i++) { try { if ((await fetch(where === "go" ? `${GO}/users/d56alice` : `${WEB}/login`)).status < 500) break; } catch {} await sleep(500); }
    await settle();
    const m0 = mem(box);
    const conns = [];
    let fail = 0, firstErr = "";
    const c = where === "bff" ? await cookie("d56alice") : null;
    for (let i = 0; i < N; i += 50) {
      const batch = [];
      for (let j = i; j < Math.min(N, i + 50); j++) {
        if (kind === "sse") {
          const url = where === "go" ? `${GO}/events` : `${WEB}/api/events`;
          const h = where === "go" ? { Authorization: `Bearer ${alice}` } : { Cookie: c };
          batch.push(open(url, h, () => {}).then((s) => { if (s.info.status !== 200) { fail++; firstErr ||= `status ${s.info.status}`; } conns.push(s); }).catch((e) => { fail++; firstErr ||= e.cause?.message ?? e.message; }));
        } else {
          batch.push(goTicket().then((t) => ws(`ws://127.0.0.1:8101/ws?ticket=${t}`)).then((s) => conns.push(s)).catch((e) => { fail++; firstErr ||= e.message; }));
        }
      }
      await Promise.all(batch);
    }
    await settle();
    const m1 = mem(box);
    console.log(`D(${where} ${kind}): ${N} 本 失敗 ${fail}${firstErr ? `（${firstErr}）` : ""}・前 ${m0} → 後 ${m1}`);
    for (const s of conns) s.close();
    await sleep(3000);
    console.log(`   閉じた後 ${mem(box)}`);
  }
  const kinds = where === "go" ? ["sse", "ws", "sse", "ws"] : ["sse", "sse"];
  for (const k of kinds) await round(k);
} else if (mode === "tabs") {
  const b = await chromium.launch();
  const ctx = await b.newContext();
  const page0 = await ctx.newPage();
  await page0.goto(`${WEB}/login`);
  await page0.fill('input[name="name"]', "d56alice");
  await page0.fill('input[name="password"]', "d56alice-password-day56-xyz");
  await page0.click('button:has-text("ログイン")');
  await page0.waitForURL(`${WEB}/`);
  await page0.close();
  for (const kind of ["sse", "ws"]) {
    const pages = [];
    const res = [];
    for (let i = 1; i <= 7; i++) {
      const pg = await ctx.newPage();
      pages.push(pg);
      const t0 = Date.now();
      let loaded;
      try {
        await pg.goto(`${WEB}/`, { timeout: 15_000 });
        loaded = `${((Date.now() - t0) / 1000).toFixed(2)} 秒`;
      } catch (e) {
        loaded = `読み込めない（${e.message.split("\n")[0]}）`;
      }
      const state = await pg.evaluate(async (kind) => {
        const wait = (p, ms) => Promise.race([p, new Promise((r) => setTimeout(() => r("待ち切れず"), ms))]);
        if (kind === "sse") {
          const es = new EventSource("/api/events");
          window.conn = es;
          return wait(new Promise((r) => { es.onopen = () => r("open"); es.onerror = () => r(`error rs=${es.readyState}`); }), 5000);
        }
        const tr = await wait(fetch("/api/events/ticket", { method: "POST" }), 5000);
        if (typeof tr === "string") return `切符 ${tr}`;
        const { ticket } = await tr.json();
        const s = new WebSocket(`ws://${location.host}/ws?ticket=${ticket}`);
        window.conn = s;
        return wait(new Promise((r) => { s.onopen = () => r("open"); s.onerror = () => r("error"); }), 5000);
      }, kind).catch((e) => `評価できない（${e.message.split("\n")[0]}）`);
      res.push(`${i} つ目: 画面 ${loaded}・${kind} ${state}`);
    }
    // 7 つ開いた後に、もう1つのタブで画面を読む
    const extra = await ctx.newPage();
    const t0 = Date.now();
    let after;
    try { await extra.goto(`${WEB}/`, { timeout: 15_000 }); after = `${((Date.now() - t0) / 1000).toFixed(2)} 秒`; } catch (e) { after = `読み込めない（${e.message.split("\n")[0]}）`; }
    console.log(`E(${kind}):\n  ${res.join("\n  ")}\n  8 つ目のタブで画面: ${after}`);
    for (const pg of [...pages, extra]) await pg.close();
    await sleep(1000);
  }
  await b.close();
} else if (mode === "ticket") {
  const wsUrl = (t) => `${WEB}/ws?ticket=${t}`;
  const t1 = await goTicket();
  console.log("F: 1回目", JSON.stringify(await upgrade(wsUrl(t1), { Origin: WEB })));
  console.log("F: 同じ切符で2回目", JSON.stringify(await upgrade(wsUrl(t1), { Origin: WEB })));
  const t3 = await goTicket();
  console.log("F: 別のオリジン", JSON.stringify(await upgrade(wsUrl(t3), { Origin: "http://evil.example" })));
  console.log("F: その切符を正しいオリジンで", JSON.stringify(await upgrade(wsUrl(t3), { Origin: WEB })));
  console.log("F: 切符なし", JSON.stringify(await upgrade(`${WEB}/ws`, { Origin: WEB })));
  const t2 = await goTicket();
  await sleep(31_000);
  console.log("F: 31 秒後", JSON.stringify(await upgrade(wsUrl(t2), { Origin: WEB })));
}
process.exit(0);
