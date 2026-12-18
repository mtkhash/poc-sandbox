// SNS の Go の API の全機能の振る舞いを、API の外から1本で記録する（day35 ステップ5〜。構造を移す前と後で、同じ出力になるかを比べる）。
// 偽の相手を同じプロセスで立てる: BFF の作り置きを消す知らせの受け口(8197)・Google の IdP(8198)・Claude API(8199)。
// 前提: api を behavior.env の環境変数で起動しておく（run-behavior.sh）。出力は uuid・時刻・トークンを別名に置き換えて、毎回同じ形にする
import { createServer } from "node:http";
import { createSign, generateKeyPairSync } from "node:crypto";
import { execSync } from "node:child_process";

const GO = "http://127.0.0.1:8101";
const HOST = "http://host.docker.internal";
const run = Date.now() % 100000;
const pw = (n) => `${n}${run} keeps the harbor lantern lit`;

// ---- 出力を毎回同じ形にする ----
const alias = new Map();
const aliasOf = (kind, v) => { const k = kind + v; if (!alias.has(k)) alias.set(k, `<${kind}${[...alias.keys()].filter((x) => x.startsWith(kind)).length + 1}>`); return alias.get(k); };
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
function norm(v, key = "") {
  if (Array.isArray(v)) return v.map((x) => norm(x, key));
  if (v && typeof v === "object") return Object.fromEntries(Object.keys(v).sort().map((k) => [k, norm(v[k], k)]));
  if (typeof v === "string") {
    if (UUID.test(v)) return aliasOf("id", v);
    if (/^\d{4}-\d\d-\d\dT/.test(v)) return "<time>";
    if (/^eyJ/.test(v)) return "<jwt>";
    if (/^sns_/.test(v)) return "<apikey>";
    if (["refreshToken", "deviceToken"].includes(key)) return "<token>";
    return v.split(String(run)).join("<run>");
  }
  return v;
}
const out = (label, r) => console.log(`${label} → ${r.status} ${r.body === null ? "" : JSON.stringify(norm(r.body))}${r.retryAfter ? ` retry-after=${r.retryAfter}` : ""}`);

async function call(method, path, body, token, headers = {}) {
  const res = await fetch(GO + path, { method, headers: { "content-type": "application/json", ...(token ? { authorization: `Bearer ${token}` } : {}), ...headers }, body: body === undefined ? undefined : JSON.stringify(body) });
  const text = await res.text();
  let parsed = null;
  try { parsed = text ? JSON.parse(text) : null; } catch { parsed = { raw: text.slice(0, 80) }; }
  return { status: res.status, body: parsed, retryAfter: res.headers.get("retry-after") };
}
const step = async (label, method, path, body, token, headers) => { const r = await call(method, path, body, token, headers); out(label, r); return r; };

// ---- 偽の BFF（作り置きを消す知らせ） ----
let tags = [];
createServer((req, res) => {
  let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => {
    if (req.headers.authorization === "Bearer local-only-revalidate-secret-sns") tags.push(...JSON.parse(b).tags);
    res.writeHead(200); res.end("{}");
  });
}).listen(8197, "0.0.0.0");
const took = async (label) => { await new Promise((ok) => setTimeout(ok, 250)); console.log(`  知らせ(${label}) → ${JSON.stringify([...new Set(tags.map((t) => t.split(String(run)).join("<run>")))].sort())}`); tags = []; };

// ---- 偽の Google ----
const { publicKey, privateKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
const jwk = { ...publicKey.export({ format: "jwk" }), kid: "k1", use: "sig", alg: "RS256" };
const b64 = (x) => Buffer.from(x).toString("base64url");
function idToken(claims) {
  const head = b64(JSON.stringify({ alg: "RS256", kid: "k1", typ: "JWT" }));
  const now = Math.floor(Date.now() / 1000);
  const body = b64(JSON.stringify({ iss: `${HOST}:8198`, aud: "test-client", iat: now, exp: now + 300, ...claims }));
  return `${head}.${body}.${createSign("RSA-SHA256").update(`${head}.${body}`).sign(privateKey, "base64url")}`;
}
createServer((req, res) => {
  const json = (o) => { res.writeHead(200, { "content-type": "application/json", "cache-control": "max-age=300" }); res.end(JSON.stringify(o)); };
  if (req.url === "/.well-known/openid-configuration") return json({ issuer: `${HOST}:8198`, jwks_uri: `${HOST}:8198/jwks` });
  if (req.url === "/jwks") return json({ keys: [jwk] });
  res.writeHead(404); res.end();
}).listen(8198, "0.0.0.0");

// ---- 偽の Claude ----
const msg = (content, stop = "end_turn") => ({ id: "msg_fake", type: "message", role: "assistant", model: "fake", content, stop_reason: stop, stop_sequence: null, usage: { input_tokens: 1, output_tokens: 1 } });
createServer((req, res) => {
  let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => {
    const r = JSON.parse(b);
    const text = JSON.stringify(r.messages);
    const reply = (m) => { res.writeHead(200, { "content-type": "application/json" }); res.end(JSON.stringify(m)); };
    if (!r.tools) { // 判定
      if (text.includes("FAILMOD")) { res.writeHead(500, { "content-type": "application/json" }); return res.end(JSON.stringify({ type: "error", error: { type: "api_error", message: "fake" } })); }
      const verdict = text.includes("BLOCKME") ? { verdict: "block", categories: ["harassment"], reason: "攻撃です" } : text.includes("REVIEWME") ? { verdict: "review", categories: ["spam"], reason: "確かめます" } : { verdict: "ok", categories: [], reason: "問題ありません" };
      return reply(msg([{ type: "text", text: JSON.stringify(verdict) }]));
    }
    const ids = [...text.matchAll(/\\"id\\":\\"([0-9a-f-]{36})\\"/g)].map((m) => m[1]);
    if (text.includes("SEARCHME") && !text.includes("tool_result")) return reply(msg([{ type: "tool_use", id: "toolu_1", name: "search_posts", input: { query: "harbor", author: "" } }], "tool_use"));
    reply(msg([{ type: "text", text: JSON.stringify({ summary: "偽の要約です。", postIds: [...ids.slice(0, 2), "00000000-0000-7000-8000-000000000000"] }) }]));
  });
}).listen(8199, "0.0.0.0");

// ======================================================================
const reg = (n, extra = {}) => call("POST", "/users", { name: `${n}${run}`, password: pw(n), displayName: n.toUpperCase(), ...extra });
const login = async (n) => (await call("POST", "/tokens", { name: `${n}${run}`, password: pw(n) })).body;
const A = `alice${run}`, B = `bob${run}`, C = `carol${run}`;

console.log("== アカウントとトークン");
out("登録 alice", await reg("alice"));
out("登録 bob", await reg("bob"));
out("登録 carol", await reg("carol"));
out("名前の重複", await reg("alice"));
out("72バイトを超えるパスワード", await call("POST", "/users", { name: `long${run}`, password: "😀".repeat(30), displayName: "L" }));
out("短いパスワード（仕様の検証）", await call("POST", "/users", { name: `short${run}`, password: "short", displayName: "S" }));
await step("ログイン 違うパスワード", "POST", "/tokens", { name: A, password: "wrong wrong wrong wrong" });
await step("ログイン 知らない名前", "POST", "/tokens", { name: `nobody${run}`, password: "wrong wrong wrong wrong" });
const al = await login("alice"), bo = await login("bob"), ca = await login("carol");
console.log("ログイン alice →", JSON.stringify(norm({ keys: Object.keys(al).sort(), tokenType: al.tokenType, expiresIn: al.expiresIn })));
const at = al.accessToken, bt = bo.accessToken, ct = ca.accessToken;
const again = await call("POST", "/tokens", { name: A, password: pw("alice"), deviceToken: al.deviceToken });
console.log("端末の印つきのログイン →", again.status);
const r1 = await step("リフレッシュ", "POST", "/tokens/refresh", { refreshToken: al.refreshToken });
await step("古いリフレッシュをもう一度（盗難とみなす）", "POST", "/tokens/refresh", { refreshToken: al.refreshToken });
await step("新しい方も止まっている", "POST", "/tokens/refresh", { refreshToken: r1.body.refreshToken });
const al2 = await login("alice");
await step("リフレッシュの取り消し", "POST", "/tokens/revoke", { refreshToken: al2.refreshToken });
await step("取り消した後のリフレッシュ", "POST", "/tokens/refresh", { refreshToken: al2.refreshToken });

console.log("== 自分とプロフィール");
await step("GET /me", "GET", "/me", undefined, at);
await step("GET /me ログインなし", "GET", "/me");
await step("GET /me 壊れたトークン", "GET", "/me", undefined, "eyJhbGciOiJIUzI1NiJ9.e30.x");
await step("PATCH /me 表示名とbio", "PATCH", "/me", { displayName: "Alice A", bio: "こんにちは" }, at); await took("PATCH me");
await step("PATCH /me 空", "PATCH", "/me", {}, at);
await step("PATCH /me bob を鍵に", "PATCH", "/me", { isPrivate: true }, bt); await took("bob 鍵");
await step("プロフィール bob（ログインなし）", "GET", `/users/${B}`);
await step("プロフィール bob（alice）", "GET", `/users/${B}`, undefined, at);
await step("プロフィール alice（自分）", "GET", `/users/${A}`, undefined, at);
await step("プロフィール 知らない人", "GET", `/users/nobody${run}`);

console.log("== フォロー");
await step("alice → bob（鍵）", "PUT", `/users/${B}/follow`, undefined, at); await took("follow bob");
await step("alice → carol", "PUT", `/users/${C}/follow`, undefined, at); await took("follow carol");
await step("alice → bob もう一度", "PUT", `/users/${B}/follow`, undefined, at);
await step("自分をフォロー", "PUT", `/users/${A}/follow`, undefined, at);
await step("知らない人をフォロー", "PUT", `/users/nobody${run}/follow`, undefined, at);
await step("ログインなしでフォロー", "PUT", `/users/${B}/follow`);
await step("carol → bob（鍵）", "PUT", `/users/${B}/follow`, undefined, ct);
await step("bob の承認待ち", "GET", "/me/follow-requests", undefined, bt);
await step("承認 alice", "POST", `/me/follow-requests/${A}`, undefined, bt); await took("approve");
await step("承認 alice もう一度", "POST", `/me/follow-requests/${A}`, undefined, bt);
await step("断る carol", "DELETE", `/me/follow-requests/${C}`, undefined, bt); await took("reject");
await step("断る carol もう一度", "DELETE", `/me/follow-requests/${C}`, undefined, bt);
await step("プロフィール bob（alice・承認後）", "GET", `/users/${B}`, undefined, at);
await step("プロフィール carol（alice）", "GET", `/users/${C}`, undefined, at);

console.log("== 投稿");
const p1 = await step("bob の投稿", "POST", "/posts", { body: "harbor lights at night" }, bt); await took("post");
const p2 = await step("alice の投稿", "POST", "/posts", { body: "first harbor post" }, at);
await step("空白だけの投稿（仕様の検証）", "POST", "/posts", { body: "   " }, at);
await step("攻撃的な投稿（判定 block）", "POST", "/posts", { body: "BLOCKME please" }, at);
const p3 = await step("きわどい投稿（判定 review）", "POST", "/posts", { body: "REVIEWME buy now" }, at);
const p4 = await step("判定に失敗した投稿（載せる）", "POST", "/posts", { body: "FAILMOD hello" }, at);
await step("ログインなしで投稿", "POST", "/posts", { body: "x" });
await step("投稿を読む（alice → bob の鍵アカウント）", "GET", `/posts/${p1.body.id}`, undefined, at);
await step("投稿を読む（carol → bob の鍵アカウント）", "GET", `/posts/${p1.body.id}`, undefined, ct);
await step("投稿を読む（ログインなし → bob）", "GET", `/posts/${p1.body.id}`);
await step("投稿を読む（ログインなし → alice）", "GET", `/posts/${p2.body.id}`);
await step("投稿 知らない id", "GET", `/posts/00000000-0000-7000-8000-000000000001`);
await step("いいね alice → bob の投稿", "PUT", `/posts/${p1.body.id}/like`, undefined, at); await took("like");
await step("いいね もう一度", "PUT", `/posts/${p1.body.id}/like`, undefined, at);
await step("いいね carol → 見えない投稿", "PUT", `/posts/${p1.body.id}/like`, undefined, ct);
await step("いいね bob → 自分の投稿", "PUT", `/posts/${p1.body.id}/like`, undefined, bt);
await step("投稿（いいね後・alice）", "GET", `/posts/${p1.body.id}`, undefined, at);
await step("いいね取り消し", "DELETE", `/posts/${p1.body.id}/like`, undefined, at); await took("unlike");
await step("いいね取り消し 見えない投稿", "DELETE", `/posts/${p1.body.id}/like`, undefined, ct);
await step("alice が bob の投稿を消す", "DELETE", `/posts/${p1.body.id}`, undefined, at);
await step("carol が bob の投稿を消す（見えない）", "DELETE", `/posts/${p1.body.id}`, undefined, ct);
const p5 = await call("POST", "/posts", { body: "to be deleted" }, bt);
await step("bob が自分の投稿を消す", "DELETE", `/posts/${p5.body.id}`, undefined, bt); await took("delete");
await step("消した投稿", "GET", `/posts/${p5.body.id}`, undefined, bt);

console.log("== 一覧");
await step("タイムライン alice", "GET", "/timeline", undefined, at);
const t1 = await call("GET", "/timeline?limit=2", undefined, at);
out("タイムライン limit=2", t1);
await step("タイムライン 次のページ", "GET", `/timeline?limit=2&cursor=${t1.body.nextCursor}`, undefined, at);
await step("タイムライン 壊れたカーソル", "GET", "/timeline?cursor=abc", undefined, at);
await step("タイムライン limit 範囲外", "GET", "/timeline?limit=0", undefined, at);
await step("タイムライン carol（bob はフォローしていない）", "GET", "/timeline", undefined, ct);
await step("タイムライン ログインなし", "GET", "/timeline");
await step("bob の投稿一覧（alice）", "GET", `/users/${B}/posts`, undefined, at);
await step("bob の投稿一覧（carol）", "GET", `/users/${B}/posts`, undefined, ct);
await step("bob の投稿一覧（ログインなし）", "GET", `/users/${B}/posts`);
await step("alice の投稿一覧（ログインなし）", "GET", `/users/${A}/posts`);
await step("alice の投稿一覧 limit=1", "GET", `/users/${A}/posts?limit=1`);
await step("知らない人の投稿一覧", "GET", `/users/nobody${run}/posts`);

console.log("== 部品");
const pt = await call("GET", "/parts/timeline", undefined, at);
out("部品 タイムライン", pt);
await step("部品 タイムライン limit=1", "GET", "/parts/timeline?limit=1", undefined, at);
await step("部品 タイムライン ログインなし", "GET", "/parts/timeline");
const aid = (await call("GET", `/users/${A}/posts`)).body.items[0].author;
const meA = (await call("GET", "/me", undefined, at)).body, meB = (await call("GET", "/me", undefined, bt)).body;
await step("部品 利用者", "GET", `/parts/users/${meA.id}`);
await step("部品 利用者 いない", "GET", `/parts/users/00000000-0000-7000-8000-000000000001`);
// 並び順は仕様にない（SQL に ORDER BY がなく、行の物理的な並びで変わる）ので、名前でそろえて出す
{ const r = await call("GET", `/parts/users?ids=${meA.id},${meB.id}`); if (Array.isArray(r.body)) r.body.sort((x, y) => x.name.localeCompare(y.name)); out("部品 利用者（まとめて）", r); }
await step("部品 いいね（alice）", "GET", `/parts/likes/${p2.body.id}`, undefined, at);
await step("部品 いいね 見えない投稿", "GET", `/parts/likes/${p1.body.id}`, undefined, ct);
{ const r = await call("GET", `/parts/likes?ids=${p1.body.id},${p2.body.id}`, undefined, at); if (Array.isArray(r.body)) r.body.sort((x, y) => x.likeCount - y.likeCount || x.postId.localeCompare(y.postId)); out("部品 いいね（まとめて）", r); }

console.log("== AI");
await step("判定の操作 ok", "POST", "/moderations", { body: "ふつうの投稿" }, at);
await step("判定の操作 block", "POST", "/moderations", { body: "BLOCKME" }, at);
await step("判定の操作 ログインなし", "POST", "/moderations", { body: "x" });
await step("判定の操作 AI が落ちた", "POST", "/moderations", { body: "FAILMOD" }, at);
await step("要約", "POST", "/timeline/summary", {}, at);
await step("要約（道具を呼ぶ問い）", "POST", "/timeline/summary", { question: "SEARCHME harbor" }, at);
await step("要約 ログインなし", "POST", "/timeline/summary", {});

console.log("== 表の中（判定の記録）");
const sql = `SELECT p.body, m.verdict, m.categories, m.reason, m.model FROM posts p JOIN moderations m ON m.post_id = p.id JOIN users u ON u.id = p.author_id WHERE u.name IN ('${A}','${B}') ORDER BY p.body`;
console.log(execSync(`docker compose exec -T db psql -U app -d sns -At -c "${sql}"`, { encoding: "utf8" }).split(String(run)).join("<run>").trim());

console.log("== API キー");
const k1 = await step("キーを作る", "POST", "/me/api-keys", { name: "script", scopes: ["write", "read"] }, at);
await step("キーの一覧", "GET", "/me/api-keys", undefined, at);
await step("キーの一覧 ログインなし", "GET", "/me/api-keys");
await step("キーで /v2/me", "GET", "/v2/me", undefined, k1.body.key);
await step("キーで 内部の口", "GET", "/me", undefined, k1.body.key);
await step("キーを作る scope なし（仕様の検証）", "POST", "/me/api-keys", { name: "x", scopes: [] }, at);
await step("bob が alice のキーを取り消す", "DELETE", `/me/api-keys/${k1.body.id}`, undefined, bt);
await step("キーを取り消す", "DELETE", `/me/api-keys/${k1.body.id}`, undefined, at);
await step("取り消し済みのキーで", "GET", "/v2/me", undefined, k1.body.key);
await step("取り消しをもう一度", "DELETE", `/me/api-keys/${k1.body.id}`, undefined, at);

console.log("== Google");
const NONCE = "nonce-value-0123456789";
const g = (sub, extra = {}) => idToken({ sub, email: `${sub}@gmail.test`, email_verified: true, nonce: NONCE, ...extra });
await step("Google ログイン 未登録", "POST", "/tokens/google", { idToken: g(`g1-${run}`), nonce: NONCE });
await step("Google ログイン nonce 違い", "POST", "/tokens/google", { idToken: g(`g1-${run}`), nonce: "another-nonce-value-xx" });
await step("Google ログイン 署名が壊れている", "POST", "/tokens/google", { idToken: g(`g1-${run}`).slice(0, -4) + "AAAA", nonce: NONCE });
await step("Google ログイン aud 違い", "POST", "/tokens/google", { idToken: g(`g1-${run}`, { aud: "other" }), nonce: NONCE });
const d = await step("Google で登録 dave", "POST", "/users/google", { idToken: g(`g1-${run}`), nonce: NONCE, name: `dave${run}`, displayName: "Dave" });
await step("Google で登録 同じ Google", "POST", "/users/google", { idToken: g(`g1-${run}`), nonce: NONCE, name: `dave2${run}`, displayName: "Dave" });
await step("Google で登録 名前の重複", "POST", "/users/google", { idToken: g(`g2-${run}`), nonce: NONCE, name: A, displayName: "X" });
await step("Google ログイン dave", "POST", "/tokens/google", { idToken: g(`g1-${run}`), nonce: NONCE });
const dt = d.body.accessToken;
await step("ひも付け一覧 dave", "GET", "/me/identities", undefined, dt);
await step("dave が Google を外す（パスワードなし）", "DELETE", "/me/identities/google", undefined, dt);
await step("alice にひも付ける", "PUT", "/me/identities/google", { idToken: g(`g3-${run}`), nonce: NONCE }, at);
await step("alice にもう一度（同じ）", "PUT", "/me/identities/google", { idToken: g(`g3-${run}`), nonce: NONCE }, at);
await step("alice に別の Google", "PUT", "/me/identities/google", { idToken: g(`g4-${run}`), nonce: NONCE }, at);
await step("bob に alice の Google", "PUT", "/me/identities/google", { idToken: g(`g3-${run}`), nonce: NONCE }, bt);
await step("ひも付け一覧 alice", "GET", "/me/identities", undefined, at);
await step("alice が Google を外す（パスワードあり）", "DELETE", "/me/identities/google", undefined, at);
await step("ひも付け一覧 alice 外した後", "GET", "/me/identities", undefined, at);
await step("外す もう一度", "DELETE", "/me/identities/google", undefined, at);
process.exit(0);
