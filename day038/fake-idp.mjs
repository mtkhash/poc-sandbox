// 偽の IdP（Google の代わり）。ディスカバリー・認可（自動で戻す）・コードの交換（PKCE を確かめる）・JWKS。
// 自分の RSA の鍵で ID トークンに署名する。誰としてログインするかは、テストが GET /_as?sub=名前 で決める。
// コンテナ（Go・Next.js）からは host.docker.internal:9100、ブラウザからは localhost:9100 で届く
import { createHash, createSign, generateKeyPairSync, randomBytes } from "node:crypto";
import http from "node:http";

const PORT = 9100;
const ISS = `http://host.docker.internal:${PORT}`;
const CLIENT_ID = process.env.GOOGLE_CLIENT_ID ?? "fake-client-id";
const { privateKey, publicKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
const jwk = { ...publicKey.export({ format: "jwk" }), kid: "fake-1", use: "sig", alg: "RS256" };
const b64 = (o) => Buffer.from(typeof o === "string" ? o : JSON.stringify(o)).toString("base64url");
const codes = new Map();
let sub = "nobody";

function idToken(s, nonce) {
  const now = Math.floor(Date.now() / 1000);
  const head = b64({ alg: "RS256", kid: "fake-1", typ: "JWT" });
  const body = b64({ iss: ISS, aud: CLIENT_ID, sub: s, nonce, iat: now, exp: now + 600, email: `${s}@fake-idp.test`, email_verified: true, name: s });
  const sig = createSign("RSA-SHA256").update(`${head}.${body}`).sign(privateKey).toString("base64url");
  return `${head}.${body}.${sig}`;
}

http.createServer(async (req, res) => {
  const u = new URL(req.url, `http://localhost:${PORT}`);
  const json = (o, h = {}) => (res.writeHead(200, { "content-type": "application/json", ...h }), res.end(JSON.stringify(o)));
  if (u.pathname === "/.well-known/openid-configuration")
    return json({ issuer: ISS, authorization_endpoint: `http://localhost:${PORT}/authorize`, token_endpoint: `${ISS}/token`, jwks_uri: `${ISS}/jwks`, id_token_signing_alg_values_supported: ["RS256"] });
  if (u.pathname === "/jwks") return json({ keys: [jwk] }, { "cache-control": "public, max-age=60" });
  if (u.pathname === "/_as") return ((sub = u.searchParams.get("sub")), json({ sub }));
  if (u.pathname === "/authorize") {
    const code = randomBytes(16).toString("hex");
    codes.set(code, { sub, nonce: u.searchParams.get("nonce"), challenge: u.searchParams.get("code_challenge") });
    const back = new URL(u.searchParams.get("redirect_uri"));
    back.search = new URLSearchParams({ code, state: u.searchParams.get("state") }).toString();
    res.writeHead(302, { location: back.toString() });
    return res.end();
  }
  if (u.pathname === "/token") {
    let raw = "";
    for await (const c of req) raw += c;
    const f = new URLSearchParams(raw);
    const c = codes.get(f.get("code"));
    codes.delete(f.get("code"));
    const ok = c && createHash("sha256").update(f.get("code_verifier") ?? "").digest("base64url") === c.challenge;
    res.writeHead(ok ? 200 : 400, { "content-type": "application/json" });
    return res.end(JSON.stringify(ok ? { id_token: idToken(c.sub, c.nonce), access_token: "unused", token_type: "Bearer" } : { error: "invalid_grant" }));
  }
  res.writeHead(404).end();
}).listen(PORT, () => console.log(`fake idp on ${PORT}, issuer ${ISS}`));
