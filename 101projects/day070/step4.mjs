// day70 ステップ4: 掲示板のトップ画面（投稿20件の題・作者＋各コメント最新3件）を、REST（day14）と GraphQL で揃える。
// 間に「1リクエストごとに DELAY ms 遅らせる中継」を立て、揃うまでの時間と応答の合計バイトを測る。
// node step4.mjs   （day14 の API を PORT=8014 で、day70 の API を 8070 で、同じ DB につないで動かしておく）
import http from "node:http";

const DELAY = Number(process.env.DELAY ?? 50);
const RUNS = Number(process.env.RUNS ?? 30);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// 中継: 受けたリクエストを DELAY ms 待ってから本物に流す（回線の往復の代わり）
function relay(port, target) {
  return new Promise((resolve) => {
    const srv = http.createServer(async (req, res) => {
      const chunks = [];
      for await (const c of req) chunks.push(c);
      await sleep(DELAY);
      const r = await fetch(target + req.url, { method: req.method, headers: { "content-type": req.headers["content-type"] ?? "", "x-loader": req.headers["x-loader"] ?? "" }, body: chunks.length ? Buffer.concat(chunks) : undefined });
      const body = Buffer.from(await r.arrayBuffer());
      res.writeHead(r.status, { "content-type": r.headers.get("content-type") ?? "" });
      res.end(body);
    });
    srv.keepAliveTimeout = 60_000;
    srv.listen(port, "127.0.0.1", () => resolve(srv));
  });
}

// 同時に limit 本まで（HTTP/1.1 のブラウザは1つのホストに6本）
async function pool(items, limit, fn) {
  const out = new Array(items.length);
  let i = 0;
  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, async () => {
    while (i < items.length) { const k = i++; out[k] = await fn(items[k]); }
  }));
  return out;
}

async function get(url) {
  const r = await fetch(url);
  const text = await r.text();
  return { json: JSON.parse(text), bytes: Buffer.byteLength(text) };
}

async function rest(base, limit) {
  const list = await get(`${base}/posts?limit=20`);
  const cs = await pool(list.json.items, limit, (p) => get(`${base}/posts/${p.id}/comments?limit=3`));
  const screen = list.json.items.map((p, i) => ({ title: p.title, authorName: p.authorName, comments: cs[i].json.items.map((c) => ({ body: c.body, authorName: c.authorName })) }));
  return { screen, requests: 1 + cs.length, bytes: list.bytes + cs.reduce((a, c) => a + c.bytes, 0) };
}

const Q = `{ posts(first: 20) { edges { node { title authorName comments(first: 3) { edges { node { body authorName } } } } } } }`;
async function gql(base) {
  const r = await fetch(`${base}/graphql`, { method: "POST", headers: { "content-type": "application/json", "x-loader": "1ms" }, body: JSON.stringify({ query: Q }) });
  const text = await r.text();
  const j = JSON.parse(text);
  const screen = j.data.posts.edges.map(({ node: p }) => ({ title: p.title, authorName: p.authorName, comments: p.comments.edges.map(({ node: c }) => c) }));
  return { screen, requests: 1, bytes: Buffer.byteLength(text) };
}

const r1 = await relay(18014, "http://127.0.0.1:8014");
const r2 = await relay(18070, "http://127.0.0.1:8070");
const cases = [
  ["REST（同時6本）", () => rest("http://127.0.0.1:18014", 6)],
  ["REST（同時20本）", () => rest("http://127.0.0.1:18014", 20)],
  ["GraphQL", () => gql("http://127.0.0.1:18070")],
];
const pct = (xs, p) => xs.toSorted((a, b) => a - b)[Math.floor(xs.length * p)];
let ref;
console.log(`中継の遅れ ${DELAY}ms、各 ${RUNS} 回\n`);
console.log("| 方式 | リクエスト | 応答の合計 | 中央値 ms | p95 ms |");
console.log("|---|---|---|---|---|");
for (const [name, fn] of cases) {
  for (let i = 0; i < 3; i++) await fn();
  const ms = []; let last;
  for (let i = 0; i < RUNS; i++) { const t = performance.now(); last = await fn(); ms.push(performance.now() - t); }
  const s = JSON.stringify(last.screen);
  ref ??= s;
  console.log(`| ${name} | ${last.requests} | ${(last.bytes / 1024).toFixed(1)} KB | ${pct(ms, 0.5).toFixed(0)} | ${pct(ms, 0.95).toFixed(0)} |${s === ref ? "" : " ※画面の中身が違う"}`);
}
r1.close(); r2.close();
process.exit(0);
