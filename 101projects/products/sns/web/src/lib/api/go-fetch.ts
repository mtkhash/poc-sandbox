import { createHmac } from "node:crypto";
import fs from "node:fs";
import { Agent, fetch as undiciFetch } from "undici";

// Go を呼ぶ時に「呼んでいるのは BFF だ」と示す（day76 ステップ5）。Go を呼ぶ所は全部この goFetch を通す。
// BFF_AUTH で選ぶ（Go と同じ値にする）。空は今までどおり:
//   - token: 要求ごとに短命の JWT（HS256、sub=sns-web、aud=sns-api、60 秒）を作り、X-Service-Token に付ける。依存を足さず node:crypto の HMAC で作る
//   - mtls:  GO_API_URL を https にし、手元の CA が発行したクライアント証明書で TLS を張る（undici の Agent を dispatcher に渡す）
const MODE = process.env.BFF_AUTH ?? "";
export const GO_URL = process.env.GO_API_URL ?? "http://127.0.0.1:8101";

const b64url = (s: string) => Buffer.from(s).toString("base64url");
const HEADER = b64url(JSON.stringify({ alg: "HS256", typ: "JWT" }));

export function serviceToken(now = Date.now()): string {
  const iat = Math.floor(now / 1000);
  const body = `${HEADER}.${b64url(JSON.stringify({ sub: "sns-web", aud: "sns-api", iat, exp: iat + 60 }))}`;
  const sig = createHmac("sha256", process.env.SERVICE_TOKEN_KEY ?? "").update(body).digest("base64url");
  return `${body}.${sig}`;
}

// 接続は Agent が使い回す（keep-alive）。握手は接続ごとに1回
let agent: Agent | undefined;
function mtlsAgent(): Agent {
  agent ??= new Agent({
    connect: {
      ca: fs.readFileSync(process.env.BFF_MTLS_CA ?? ""),
      cert: fs.readFileSync(process.env.BFF_MTLS_CERT ?? ""),
      key: fs.readFileSync(process.env.BFF_MTLS_KEY ?? ""),
    },
  });
  return agent;
}

export function goFetch(input: Request | string | URL, init?: RequestInit): Promise<Response> {
  if (MODE === "token") {
    const req = new Request(input, init);
    req.headers.set("X-Service-Token", serviceToken());
    return fetch(req);
  }
  if (MODE === "mtls") {
    // Next.js が書き換えた fetch は、dispatcher の欄を落として送り、証明書なし・既定の CA で確かめて
    // UNABLE_TO_VERIFY_LEAF_SIGNATURE で落ちた（Next.js の外の Node の fetch では効いた）。そこで undici の fetch を直に使う。
    // 払うもの: Next.js と @vercel/otel の fetch の計装（スパン）を通らない（traceparent は goClient が自分で付ける）
    const req = new Request(input, init);
    return undiciFetch(req.url, {
      method: req.method,
      headers: [...req.headers], // 型が undici と Node で別物なので、組の配列で渡す
      body: req.body as never, // 同じ ReadableStream だが、型は undici と Node で別物
      duplex: "half",
      signal: req.signal,
      dispatcher: mtlsAgent(),
    }) as unknown as Promise<Response>;
  }
  return fetch(input, init);
}
