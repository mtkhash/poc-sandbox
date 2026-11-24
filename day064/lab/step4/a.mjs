// day64 ステップ4 A: 同じ利用者で GET /timeline を lb（8103）に毎秒20件を30秒。世代を引いた回数は pg_stat_statements で数える（a.sh）
//   node a.mjs <token>  → 状態ごとの数を JSON で
const token = process.argv[2];
const LB = "http://127.0.0.1:8103";
const codes = {};
const t0 = Date.now();
const all = [];
for (let i = 0; i < 600; i++) {
  const due = t0 + i * 50;
  await new Promise((ok) => setTimeout(ok, Math.max(0, due - Date.now())));
  all.push(fetch(`${LB}/timeline`, { headers: { Authorization: `Bearer ${token}` } }).then((r) => { codes[r.status] = (codes[r.status] || 0) + 1; return r.arrayBuffer(); }).catch((e) => { codes.err = (codes.err || 0) + 1; }));
}
await Promise.all(all);
console.log(JSON.stringify({ sent: 600, sec: (Date.now() - t0) / 1000, codes }));
