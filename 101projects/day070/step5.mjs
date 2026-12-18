// day70 ステップ5: 重いクエリを送り、状態コード・応答の大きさ・時間・SQL の本数を見る
// node step5.mjs [a|b|c|screen ...]   （API は http://localhost:8070。GQL_COMPLEXITY で上限を付けて起動し直して比べる）
const URL = process.env.GQL_URL ?? "http://localhost:8070/graphql";
const LOADER = process.env.LOADER ?? "1ms";

// (a) 投稿 → コメント → 投稿 … を depth 往復
function deep(depth) {
  let inner = "body";
  for (let i = 0; i < depth; i++) inner = `body post { title comments(first: 5) { edges { node { ${inner} } } } }`;
  return `{ posts(first: 20) { edges { node { title comments(first: 5) { edges { node { ${inner} } } } } } } }`;
}
const screen = (n, m) => `{ posts(first: ${n}) { edges { node { title authorName comments(first: ${m}) { edges { node { body authorName } } } } } } }`;
const queries = {
  screen: screen(20, 3),
  a: deep(Number(process.env.DEPTH ?? 6)),
  b: `{ ${Array.from({ length: 100 }, (_, i) => `a${i}: posts(first: 100) { edges { node { title } } }`).join(" ")} }`,
  c: screen(100, 100),
};

console.log("| クエリ | クエリの長さ | 状態 | 応答 | 時間 | SQL | エラー |");
console.log("|---|---|---|---|---|---|---|");
for (const name of process.argv.slice(2).length ? process.argv.slice(2) : ["screen", "a", "b", "c"]) {
  const q = queries[name];
  const t = performance.now();
  const r = await fetch(URL, { method: "POST", headers: { "content-type": "application/json", "x-loader": LOADER }, body: JSON.stringify({ query: q }) });
  const buf = Buffer.from(await r.arrayBuffer());
  const ms = performance.now() - t;
  const tail = buf.subarray(Math.max(0, buf.length - 200)).toString();
  const sql = tail.match(/"sql":(\d+)/)?.[1] ?? "-";
  const err = buf.length < 2000 ? (JSON.parse(buf).errors?.[0]?.message ?? "") : "";
  const size = buf.length > 1 << 20 ? `${(buf.length / (1 << 20)).toFixed(1)} MB` : `${(buf.length / 1024).toFixed(1)} KB`;
  console.log(`| ${name} | ${q.length} B | ${r.status} | ${size} | ${(ms / 1000).toFixed(2)} s | ${sql} | ${err} |`);
}
