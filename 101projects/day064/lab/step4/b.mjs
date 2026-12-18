// day64 ステップ4 B: 止めてから効くまで。api（8101）・api2（8102）に直に 100ms ごとに GET /timeline を送りながら、
// api（8101）でパスワードのリセットを確かめて世代を進め、各台で 401 になるまでの ms を出す。 node b.mjs <回>
const MAIL = "http://127.0.0.1:8025/api/v1", PW = "spof-password-day64-river";
const rep = process.argv[2];
const name = `spof64g${rep}${Date.now() % 100000}`, email = `${name}@example.test`;
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms));
async function call(base, method, path, token, body) {
  const r = await fetch(base + path, { method, headers: { ...(token && { Authorization: `Bearer ${token}` }), ...(body && { "Content-Type": "application/json" }) }, body: body && JSON.stringify(body) });
  const t = await r.text();
  if (!r.ok) throw new Error(`${method} ${path} ${r.status} ${t}`);
  return t ? JSON.parse(t) : null;
}
async function mailToken(word, after) {
  for (let i = 0; i < 60; i++) {
    const r = await (await fetch(`${MAIL}/search?query=${encodeURIComponent(`to:${email}`)}&limit=5`)).json();
    for (const m of r.messages ?? []) {
      if (new Date(m.Created).getTime() <= after) continue;
      const text = (await (await fetch(`${MAIL}/message/${m.ID}`)).json()).Text;
      const t = text.match(new RegExp(`${word}#token=(\\S+)`));
      if (t) return t[1];
    }
    await sleep(250);
  }
  throw new Error(`メールが来ない: ${word}`);
}
const A = "http://127.0.0.1:8101", B = "http://127.0.0.1:8102";
let t = Date.now() - 1000;
await call(A, "POST", "/users", null, { name, password: PW, displayName: name, email });
const tok0 = (await call(A, "POST", "/tokens", null, { name, password: PW })).accessToken;
await call(A, "POST", "/email-verifications/confirm", tok0, { token: await mailToken("verify-email", t) });
const tok = (await call(A, "POST", "/tokens", null, { name, password: PW })).accessToken;
// 両方の台に 100ms ごとに送り、覚えさせておく
const first401 = {}, last200 = {};
let confirmedAt = 0, stop = false;
const poll = async (label, base) => {
  while (!stop) {
    const s = Date.now();
    const r = await fetch(`${base}/timeline`, { headers: { Authorization: `Bearer ${tok}` } });
    await r.arrayBuffer();
    if (confirmedAt) {
      if (r.status === 401 && first401[label] === undefined) first401[label] = s - confirmedAt;
      if (r.status === 200) last200[label] = s - confirmedAt;
    }
    if (first401.api !== undefined && first401.api2 !== undefined) stop = true;
    await sleep(Math.max(0, 100 - (Date.now() - s)));
  }
};
const polls = [poll("api", A), poll("api2", B)];
await sleep(1500 + Number(rep) * 900); // 覚えた時刻からの位置を回ごとにずらす
t = Date.now() - 1000;
await call(A, "POST", "/password-resets", null, { email });
const rt = await mailToken("reset/confirm", t);
await call(A, "POST", "/password-resets/confirm", null, { token: rt, password: PW + "-new" });
confirmedAt = Date.now();
setTimeout(() => (stop = true), 15000);
await Promise.all(polls);
console.log(JSON.stringify({ rep, name, first401_ms: first401, last200_ms: last200 }));
