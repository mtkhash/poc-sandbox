import { createHash } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { NextResponse, type NextRequest } from "next/server";
import { seal, unseal } from "~/lib/seal";
import { GO_URL, goFetch } from "~/lib/api/go-fetch";
import { COOKIE_OPTIONS, REFRESH_MARGIN_MS } from "~/lib/session-shared";

// 描画の前に動く。2つの仕事をする
// 1. ログインが要るページで、ログインの Cookie がなければ、描き始める前に /login へ 307 で送る。
//    Cache Components では、ページは殻を先に送ってから中身を流すので、中身の requireLogin の redirect は
//    200 の後の <meta http-equiv="refresh"> とクライアントでの切り替えになった（ステップ5）。
//    ここで見るのは Cookie があるかだけ（DB は引かない）。古い Cookie は、これまでどおり中身の redirect で送る
// 2. Cookie に入れる方式（BFF_SESSION_STORE=cookie）の時、期限の近いトークンを描画の前に更新し、
//    新しい Cookie を、応答（ブラウザへ）とリクエスト（この後の Server Component へ）の両方に書く
const COOKIE = "bff";
const GO = GO_URL;
const NEEDS_LOGIN = ["/", "/requests", "/settings", "/moderation"];

// CSP（day59 ステップ5）。要求ごとに使い捨ての nonce を作り、script-src に入れる。Next.js は、要求の
// Content-Security-Policy（か -Report-Only）の見出しから nonce を読み、自分の <script> に付ける（parse-request-headers.js）。
// ただし Cache Components のページは、殻（ビルドの時に作った HTML）を先に送る。殻の <script> はビルドの時に書かれたので nonce がない
// （外のチャンク 10 件と、インライン 2 件: $RT の時刻・TURBOPACK のチャンクの登録）。'strict-dynamic' にすると 'self' が効かなくなり、
// 殻のスクリプトが全部止まって、どのページもハイドレーションされなかった。そこで:
//   - 外のチャンク: 'self'（同じオリジンの <script src> を許す。'strict-dynamic' は付けない）
//   - 殻のインライン: 起動の時に殻の HTML を読み、nonce のないインラインのスクリプトのハッシュを許す（ビルドごとに決まる）
//   - 流した中身（Suspense の中・RSC の payload）: 要求ごとの nonce
// 本文に紛れ込んだ <img onerror> や <script>…</script> は、どれにも当たらないので止まる。同じオリジンの <script src> は通る（'self' の分だけ弱い）。
// CSP_MODE: off = 付けない、report = Report-Only（止めずに報告だけ）、enforce = 止める（既定）。
// 方針を変える時は、先に report で出して違反を数える（strict-dynamic のまま強制していたら、全部のページの JS が止まっていた）
const CSP_MODE = process.env.CSP_MODE ?? "enforce";
// 画像の署名付き URL・画像の PUT の宛先（day55）。ブラウザから見える置き場所のオリジン
const STORAGE = process.env.STORAGE_PUBLIC_ENDPOINT ? new URL(process.env.STORAGE_PUBLIC_ENDPOINT).origin : "";
const SHELL_HASHES = shellHashes();
// GA4（day78 ステップ4）。GA_ID がある時だけ、gtag.js の読み込み元と、送り先（/g/collect）を許す
const GA_SCRIPT = process.env.GA_ID ? " https://www.googletagmanager.com" : "";
const GA_CONNECT = process.env.GA_ID ? " https://*.google-analytics.com https://*.analytics.google.com https://*.googletagmanager.com" : "";

// 殻の HTML（.next/server/app の *.html）の、nonce も src もない <script> の中身の sha256。next dev では殻がないので空
function shellHashes(): string[] {
  const out = new Set<string>();
  const walk = (dir: string) => {
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      const p = path.join(dir, e.name);
      if (e.isDirectory()) walk(p);
      else if (e.name.endsWith(".html")) {
        for (const m of fs.readFileSync(p, "utf8").matchAll(/<script([^>]*)>([\s\S]*?)<\/script>/g)) {
          const [, attrs = "", body = ""] = m;
          if (!attrs.includes("src=") && !attrs.includes("nonce=")) out.add(`'sha256-${createHash("sha256").update(body).digest("base64")}'`);
        }
      }
    }
  };
  try {
    walk(path.join(process.cwd(), ".next/server/app"));
  } catch {
    // 殻がない（next dev）
  }
  console.log(JSON.stringify({ level: "INFO", msg: "csp shell hashes", count: out.size }));
  return [...out];
}

function csp(nonce: string) {
  return [
    "default-src 'self'",
    // 開発の時だけ、React がエラーのスタックを作り直すのに eval を使う（Next.js のドキュメント）
    `script-src 'self'${GA_SCRIPT} 'nonce-${nonce}' ${SHELL_HASHES.join(" ")}${process.env.NODE_ENV === "development" ? " 'unsafe-eval'" : ""}`,
    // React・Next.js が style 属性を書くので、style は inline を許す（スクリプトは実行されない）
    "style-src 'self' 'unsafe-inline'",
    `img-src 'self' blob: data: ${STORAGE}`,
    `connect-src 'self' ${STORAGE}${GA_CONNECT}`,
    "object-src 'none'",
    "base-uri 'self'",
    "frame-ancestors 'none'",
    "form-action 'self'",
    // report-uri は古い形（各ブラウザ）、report-to は Reporting API（Chromium）。両方あれば Chromium は report-to を使う。
    // headless の Chromium は report-to にすると 70 秒待っても1件も送らず、report-uri だけなら 5 秒で届いた（day59 ステップ5）。既定は report-uri だけ、CSP_REPORT_TO=1 で足す
    "report-uri /api/csp-report",
    ...(process.env.CSP_REPORT_TO === "1" ? ["report-to csp"] : []),
  ].join("; ");
}

// 応答（と、この後の描画）に CSP を付ける
function withCsp(req: NextRequest, run: (headers: Headers) => NextResponse): NextResponse {
  if (CSP_MODE === "off") return run(req.headers);
  const nonce = Buffer.from(crypto.getRandomValues(new Uint8Array(16))).toString("base64");
  const name = CSP_MODE === "report" ? "Content-Security-Policy-Report-Only" : "Content-Security-Policy";
  const value = csp(nonce);
  const headers = new Headers(req.headers);
  headers.set(name, value);
  headers.set("x-nonce", nonce);
  const res = run(headers);
  res.headers.set(name, value);
  // Reporting API の宛先は絶対の URL で書く。req.nextUrl のオリジンは web の待ち受け（0.0.0.0:3000）なので、edge が渡す Host と X-Forwarded-Proto から作る
  if (process.env.CSP_REPORT_TO === "1") {
    const origin = `${req.headers.get("x-forwarded-proto") ?? "http"}://${req.headers.get("host")}`;
    res.headers.set("Reporting-Endpoints", `csp="${origin}/api/csp-report"`);
  }
  return res;
}

export async function proxy(req: NextRequest) {
  const inner = await session(req);
  if (inner.kind === "redirect") return inner.res;
  // session の中の req.cookies.set・delete は req.headers の cookie を書き換えるので、写した見出しにも入っている
  return withCsp(req, (headers) => {
    const r = NextResponse.next({ request: { headers } });
    inner.apply(r);
    return r;
  });
}

type Inner = { kind: "redirect"; res: NextResponse } | { kind: "next"; apply: (r: NextResponse) => void };

// ログインの Cookie と、Cookie に入れる方式のトークンの更新（もとの proxy の中身）
async function session(req: NextRequest): Promise<Inner> {
  const none: Inner = { kind: "next", apply: () => {} };
  const cookieName = process.env.BFF_SESSION_STORE === "cookie" ? COOKIE : "sid";
  if (req.method === "GET" && NEEDS_LOGIN.includes(req.nextUrl.pathname) && !req.cookies.has(cookieName)) {
    return { kind: "redirect", res: NextResponse.redirect(new URL("/login", req.url), 307) };
  }
  // OAuth の同意の画面（day68 ステップ2）。未ログインなら、戻り先を 10 分だけ預けてログインへ。ログインの後に afterLogin が戻す
  if (req.method === "GET" && req.nextUrl.pathname === "/oauth/authorize" && !req.cookies.has(cookieName)) {
    const res = NextResponse.redirect(new URL("/login", req.url), 307);
    res.cookies.set("oauth_return", req.nextUrl.pathname + req.nextUrl.search, { ...COOKIE_OPTIONS, maxAge: 600 });
    return { kind: "redirect", res };
  }
  if (process.env.BFF_SESSION_STORE !== "cookie") return none;
  const raw = req.cookies.get(COOKIE)?.value;
  const s = raw ? unseal(raw) : null;
  if (!s || s.accessExpiresAt.getTime() - Date.now() > REFRESH_MARGIN_MS) return none;

  const res = await goFetch(`${GO}/tokens/refresh`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ refreshToken: s.refreshToken }),
  });
  if (!res.ok) {
    req.cookies.delete(COOKIE);
    return { kind: "next", apply: (r) => r.cookies.delete(COOKIE) };
  }
  const pair = (await res.json()) as { accessToken: string; refreshToken: string; expiresIn: number };
  const v = seal({ ...s, accessToken: pair.accessToken, accessExpiresAt: new Date(Date.now() + pair.expiresIn * 1000), refreshToken: pair.refreshToken });
  req.cookies.set(COOKIE, v);
  return { kind: "next", apply: (r) => r.cookies.set(COOKIE, v, COOKIE_OPTIONS) };
}

export const config = { matcher: ["/((?!_next/|favicon.ico).*)"] };
