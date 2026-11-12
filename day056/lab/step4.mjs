// day56 ステップ4: Go を2台に（profile lb）。知らせが台をまたいで届くか・切符・Redis が止まった時。
//   node step4.mjs deliver   … A・B: SSE（edge → BFF → GO_API_URL）と WS（edge → EDGE_WS_UPSTREAM）を開き、いいね 30 回を LIKE_BASE（既定 lb 8103）に打つ
//   node step4.mjs ticket    … C: api（8101）で使った切符を api2（8102）で使う・別のオリジンで断った切符を正しいオリジンで使う
//   node step4.mjs redis     … D・E: api・api2 に直に SSE を1本ずつ（自前の張り直し、Last-Event-ID 付き）。Redis を止めた間に各台へいいね3回、起こして届いた数
// ステップ7で WebSocket・切符・LAB_NOTICE_NORESYNC・LAB_NOTICE_FALLBACK を外したので、このスクリプトは動かない。ステップ4のコミット（7ca8412）に戻して流す。
import { execSync } from "node:child_process";
import http from "node:http";
import { WEB, call, cookie, login, median, open, sleep } from "./lib.mjs";

const SNS = new URL("../../products/sns", import.meta.url).pathname;
const API1 = "http://127.0.0.1:8101";
const API2 = "http://127.0.0.1:8102";
const LIKE_BASE = process.env.LIKE_BASE ?? "http://127.0.0.1:8103";
const mode = process.argv[2];
const alice = await login("d56alice");
const bob = await login("d56bob");

async function at(base, method, path, token) {
  const t0 = performance.now();
  const r = await fetch(base + path, { method, headers: { Authorization: `Bearer ${token}` } });
  await r.text();
  return { status: r.status, ms: performance.now() - t0 };
}
const newPost = async () => (await call("POST", "/posts", { body: `day56 s4 ${Date.now()} ${Math.random()}` }, alice)).body.id;
async function like(base, id) {
  await at(base, "DELETE", `/posts/${id}/like`, bob);
  return at(base, "PUT", `/posts/${id}/like`, bob);
}
const compose = (args) => execSync(`docker compose ${args}`, { cwd: SNS, stdio: "pipe" }).toString();

// upgrade は、生の HTTP で Upgrade を頼む（Origin を付けられるように。ステップ3と同じ）
function upgrade(url, headers = {}) {
  return new Promise((resolve) => {
    const u = new URL(url);
    const req = http.request({
      host: u.hostname, port: u.port, path: u.pathname + u.search,
      headers: { Connection: "Upgrade", Upgrade: "websocket", "Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "dGhlIHNhbXBsZSBub25jZQ==", ...headers },
    });
    req.on("upgrade", (res, sock) => { sock.destroy(); resolve({ status: res.statusCode }); });
    req.on("response", (res) => { let b = ""; res.on("data", (d) => (b += d)); res.on("end", () => resolve({ status: res.statusCode, body: b.slice(0, 160) })); });
    req.on("error", (e) => resolve({ status: "error", body: e.message }));
    req.end();
  });
}

if (mode === "deliver") {
  const c = await cookie("d56alice");
  const p = await newPost();
  const n = 30;
  // SSE（BFF 経由）と WS（edge の /ws 経由）を両方開き、1回のいいねで両方に届くかを見る
  const got = { sse: new Map(), ws: new Map() };
  let t0 = 0, round = -1;
  const sse = await open(`${WEB}/api/events`, { Cookie: c }, (now, text) => {
    if (text.includes("event: like")) for (const _ of text.split("event: like").slice(1)) if (!got.sse.has(round)) got.sse.set(round, now - t0);
  });
  const tr = await fetch(`${WEB}/api/events/ticket`, { method: "POST", headers: { Cookie: c } });
  const ticket = (await tr.json()).ticket;
  const ws = await new Promise((res, rej) => {
    const s = new WebSocket(`${WEB.replace("http", "ws")}/ws?ticket=${ticket}`);
    s.onopen = () => res(s);
    s.onerror = () => rej(new Error("ws error"));
  });
  ws.onmessage = (m) => {
    const now = performance.now();
    if (JSON.parse(m.data).type === "like" && !got.ws.has(round)) got.ws.set(round, now - t0);
  };
  await sleep(500);
  const statuses = [];
  for (let i = 0; i < n; i++) {
    // 外すのは api に直に（lb に通すと、外す・付けるが交互に2台に振られ、付けるのがいつも同じ台に当たった）
    await at(API1, "DELETE", `/posts/${p}/like`, bob);
    round = i;
    t0 = performance.now();
    const r = await at(LIKE_BASE, "PUT", `/posts/${p}/like`, bob);
    statuses.push(r.status);
    await sleep(300);
  }
  await sleep(1000);
  sse.close();
  ws.close();
  for (const k of ["sse", "ws"]) {
    const ms = [...got[k].values()];
    const which = Array.from({ length: n }, (_, i) => (got[k].has(i) ? "o" : "x")).join("");
    console.log(`${k}: 届いた ${got[k].size}/${n}・中央値 ${ms.length ? median(ms).toFixed(1) : "—"}ms・最大 ${ms.length ? Math.max(...ms).toFixed(1) : "—"}ms・各回 ${which}`);
    console.log(`${k}: 各回の ms ${Array.from({ length: n }, (_, i) => (got[k].has(i) ? got[k].get(i).toFixed(1) : "x")).join(" ")}`);
  }
  console.log(`PUT の応答: ${[...new Set(statuses)].join(",")}`);
  process.exit(0);
}

if (mode === "ticket") {
  const ticket = async (base) => {
    const r = await fetch(base + "/events/tickets", { method: "POST", headers: { Authorization: `Bearer ${alice}` } });
    return (await r.json()).ticket;
  };
  const wsUrl = (base, t) => `${base.replace("http", "ws")}/ws?ticket=${t}`;
  const t = await ticket(API1);
  console.log("C: api で1回目", JSON.stringify(await upgrade(wsUrl(API1, t), { Origin: WEB })));
  console.log("C: 同じ切符を api2 で", JSON.stringify(await upgrade(wsUrl(API2, t), { Origin: WEB })));
  console.log("C: 同じ切符を api でもう一度", JSON.stringify(await upgrade(wsUrl(API1, t), { Origin: WEB })));
  const t2 = await ticket(API1);
  console.log("C: 別のオリジンで", JSON.stringify(await upgrade(wsUrl(API1, t2), { Origin: "http://evil.example" })));
  console.log("C: その切符を正しいオリジンで", JSON.stringify(await upgrade(wsUrl(API1, t2), { Origin: WEB })));
  process.exit(0);
}

if (mode === "redis") {
  // 自前の SSE の張り直し: 切れたら 3 秒待ち、最後に受けた id を Last-Event-ID に付けて開き直す（ブラウザの EventSource と同じ形）
  function client(name, base) {
    const st = { name, lastId: null, likes: [], opens: [], closes: [] };
    const t00 = performance.now();
    const rel = () => ((performance.now() - t00) / 1000);
    (async () => {
      for (;;) {
        const h = { Authorization: `Bearer ${alice}` };
        if (st.lastId) h["Last-Event-ID"] = st.lastId;
        try {
          let buf = "";
          const s = await open(`${base}/events`, h, (_, text) => {
            buf += text;
            let i;
            while ((i = buf.indexOf("\n\n")) >= 0) {
              const block = buf.slice(0, i);
              buf = buf.slice(i + 2);
              const id = block.match(/^id: (\d+)/m)?.[1];
              if (id) st.lastId = id;
              if (/^event: like/m.test(block)) st.likes.push({ id: Number(id), at: rel() });
            }
          });
          st.opens.push({ at: rel(), status: s.info.status, lastEventId: h["Last-Event-ID"] ?? null });
          const r = await s.closed;
          st.closes.push({ at: rel(), how: r.how });
        } catch (e) {
          st.closes.push({ at: rel(), how: `open に失敗 ${e.message}` });
        }
        await sleep(3000);
      }
    })();
    st.rel = rel;
    return st;
  }
  const posts = [];
  for (let i = 0; i < 6; i++) posts.push(await newPost());
  const c1 = client("api の接続", API1);
  const c2 = client("api2 の接続", API2);
  await sleep(1500);
  const before = { c1: c1.likes.length, c2: c2.likes.length };
  const tStop = c1.rel();
  compose("stop redis");
  console.log(`redis を止めた（${tStop.toFixed(1)}〜${c1.rel().toFixed(1)} 秒）`);
  const puts = [];
  for (let i = 0; i < 3; i++) {
    puts.push({ to: "api", ...(await like(API1, posts[i])) });
    puts.push({ to: "api2", ...(await like(API2, posts[3 + i])) });
  }
  await sleep(10_000 - 0);
  const tStart = c1.rel();
  compose("start redis");
  console.log(`redis を起こした（${tStart.toFixed(1)}〜${c1.rel().toFixed(1)} 秒）`);
  await sleep(15_000);
  console.log("PUT（止めている間）:", puts.map((p) => `${p.to} ${p.status} ${p.ms.toFixed(0)}ms`).join(" / "));
  for (const c of [c1, c2]) {
    console.log(`${c.name}: 止める前に受けた ${before[c === c1 ? "c1" : "c2"]} 件・後で受けた like ${c.likes.length} 件 ${JSON.stringify(c.likes.map((l) => [l.id, +l.at.toFixed(1)]))}`);
    console.log(`  open ${JSON.stringify(c.opens.map((o) => [+o.at.toFixed(1), o.status, o.lastEventId]))}`);
    console.log(`  close ${JSON.stringify(c.closes.map((o) => [+o.at.toFixed(1), o.how]))}`);
  }
  // 止めていない時の PUT の時間（比べるため）
  const ok = [];
  for (let i = 0; i < 20; i++) ok.push((await like(API1, posts[0])).ms);
  console.log(`E: Redis ありの時の PUT の中央値 ${median(ok).toFixed(1)}ms`);
  process.exit(0);
}
console.log("deliver | ticket | redis");
