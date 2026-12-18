// day60 ステップ5: 偽の IdP。Google は Back-Channel Logout を出さないので、手元で ID トークンと logout token を作る。
//   node step5-idp.mjs   （127.0.0.1 ではなく 0.0.0.0:8199。Go のコンテナからは host.docker.internal:8199 で届く）
// 認可の画面は作らない。ID トークンは POST /id-token に sub・nonce を渡すと、署名して返す
import http from "node:http";
import crypto from "node:crypto";

const PORT = Number(process.env.PORT || 8199);
const ISSUER = process.env.ISSUER || `http://host.docker.internal:${PORT}`;
const CLIENT_ID = process.env.CLIENT_ID || "lab-client.day60";
const KID = "lab-k1";
const main = crypto.generateKeyPairSync("rsa", { modulusLength: 2048 });
const other = crypto.generateKeyPairSync("rsa", { modulusLength: 2048 }); // 「別の鍵で署名」用（kid は同じにする）
const jwk = main.publicKey.export({ format: "jwk" });

const b64 = (o) => Buffer.from(typeof o === "string" ? o : JSON.stringify(o)).toString("base64url");
function sign(payload, key = main.privateKey, typ = "JWT") {
  const head = b64({ alg: "RS256", kid: KID, typ });
  const body = b64(payload);
  const sig = crypto.sign("sha256", Buffer.from(`${head}.${body}`), key).toString("base64url");
  return `${head}.${body}.${sig}`;
}
const now = () => Math.floor(Date.now() / 1000);
const EVENT = "http://schemas.openid.net/event/backchannel-logout";

// logout token。variant で、わざと正しくない形を作る
function logoutToken(sub, variant = "ok") {
  const p = { iss: ISSUER, aud: CLIENT_ID, iat: now(), exp: now() + 120, jti: crypto.randomUUID(), sub, events: { [EVENT]: {} } };
  let key = main.privateKey;
  switch (variant) {
    case "nonce": p.nonce = "n-" + crypto.randomUUID(); break; // ID トークンと取り違えさせる形
    case "noevents": delete p.events; break;
    case "wrongevent": p.events = { "http://schemas.openid.net/event/other": {} }; break;
    case "expired": p.iat = now() - 600; p.exp = now() - 300; break;
    case "aud": p.aud = "someone-else"; break;
    case "otherkey": key = other.privateKey; break;
    case "nojti": delete p.jti; break;
    case "sidonly": delete p.sub; p.sid = "sid-" + crypto.randomUUID(); break;
    case "oldiat": delete p.exp; p.iat = now() - 3600; break; // exp なし・1時間前の iat
    case "idtoken": return sign({ iss: ISSUER, aud: CLIENT_ID, iat: now(), exp: now() + 3600, sub, nonce: "x" }); // 本物の ID トークン
  }
  return sign(p, key, "logout+jwt");
}

const json = (res, code, o, headers = {}) => {
  res.writeHead(code, { "Content-Type": "application/json", ...headers });
  res.end(JSON.stringify(o));
};
const readBody = (req) => new Promise((r) => { let s = ""; req.on("data", (c) => (s += c)); req.on("end", () => r(s ? JSON.parse(s) : {})); });

http.createServer(async (req, res) => {
  const url = new URL(req.url, "http://x");
  if (req.method === "GET" && url.pathname === "/.well-known/openid-configuration") {
    return json(res, 200, { issuer: ISSUER, jwks_uri: `${ISSUER}/jwks`, id_token_signing_alg_values_supported: ["RS256"], backchannel_logout_supported: true });
  }
  if (req.method === "GET" && url.pathname === "/jwks") {
    return json(res, 200, { keys: [{ ...jwk, kid: KID, use: "sig", alg: "RS256" }] }, { "Cache-Control": "public, max-age=300" });
  }
  if (req.method === "POST" && url.pathname === "/id-token") {
    const b = await readBody(req);
    const p = { iss: ISSUER, aud: CLIENT_ID, iat: now(), exp: now() + 3600, sub: b.sub, nonce: b.nonce, email: b.email ?? `${b.sub}@lab.example`, email_verified: true };
    return json(res, 200, { id_token: sign(p) });
  }
  if (req.method === "POST" && url.pathname === "/logout-token") {
    const b = await readBody(req);
    return json(res, 200, { logout_token: logoutToken(b.sub, b.variant) });
  }
  json(res, 404, { error: "not found" });
}).listen(PORT, "0.0.0.0", () => console.log(`fake idp ${ISSUER} client_id=${CLIENT_ID}`));
