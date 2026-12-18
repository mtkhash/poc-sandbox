// day70: クエリを繰り返し投げ、SQL の本数（extensions.sql）・応答の大きさ・時間（中央値・p95）を表にする
// node bench.mjs step2   （API は http://localhost:8070 で動かしておく）
// LOADER=on node bench.mjs step2   （ステップ3: DataLoader を使う。LOADER=1ms で wait を変える）
const URL = process.env.GQL_URL ?? "http://localhost:8070/graphql";
const RUNS = Number(process.env.RUNS ?? 50);

const A = (n) => `{ posts(first: ${n}) { edges { node { title comments(first: 3) { edges { node { body } } } } } } }`;
const B = (n) => `{ posts(first: ${n}) { edges { node { title comments(first: 3) { edges { node { body post { title } } } } } } } }`;

const suites = {
  step2: [
    ["A", 10, A(10)], ["A", 20, A(20)], ["A", 100, A(100)],
    ["B", 10, B(10)], ["B", 20, B(20)], ["B", 100, B(100)],
  ],
};

async function once(query, headers = {}) {
  const t = performance.now();
  const res = await fetch(URL, { method: "POST", headers: { "content-type": "application/json", ...headers }, body: JSON.stringify({ query }) });
  const text = await res.text();
  const ms = performance.now() - t;
  const j = JSON.parse(text);
  if (j.errors) throw new Error(JSON.stringify(j.errors));
  return { ms, bytes: Buffer.byteLength(text), sql: j.extensions?.sql };
}

const pct = (xs, p) => xs.toSorted((a, b) => a - b)[Math.min(xs.length - 1, Math.floor(xs.length * p))];

const suite = suites[process.argv[2] ?? "step2"];
const headers = process.env.LOADER ? { "x-loader": process.env.LOADER } : {};
console.log("| クエリ | N | SQL の本数 | 応答 | 中央値 ms | p95 ms |");
console.log("|---|---|---|---|---|---|");
for (const [name, n, q] of suite) {
  for (let i = 0; i < 5; i++) await once(q, headers); // 温める
  const rs = [];
  for (let i = 0; i < RUNS; i++) rs.push(await once(q, headers));
  const ms = rs.map((r) => r.ms);
  console.log(`| ${name} | ${n} | ${rs[0].sql} | ${(rs[0].bytes / 1024).toFixed(1)} KB | ${pct(ms, 0.5).toFixed(1)} | ${pct(ms, 0.95).toFixed(1)} |`);
}
