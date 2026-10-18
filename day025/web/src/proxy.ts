import { NextResponse, type NextRequest } from "next/server";
import { seal, unseal } from "~/lib/seal";
import { COOKIE_OPTIONS, REFRESH_MARGIN_MS } from "~/lib/session-shared";

// Cookie に入れる方式（BFF_SESSION_STORE=cookie）でだけ働く。期限の近いトークンを描画の前に更新し、
// 新しい Cookie を、応答（ブラウザへ）とリクエスト（この後の Server Component へ）の両方に書く
const COOKIE = "bff";
const GO = process.env.GO_API_URL ?? "http://127.0.0.1:8101";

export async function proxy(req: NextRequest) {
  if (process.env.BFF_SESSION_STORE !== "cookie") return NextResponse.next();
  const raw = req.cookies.get(COOKIE)?.value;
  const s = raw ? unseal(raw) : null;
  if (!s || s.accessExpiresAt.getTime() - Date.now() > REFRESH_MARGIN_MS) return NextResponse.next();

  const res = await fetch(`${GO}/tokens/refresh`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ refreshToken: s.refreshToken }),
  });
  if (!res.ok) {
    req.cookies.delete(COOKIE);
    const r = NextResponse.next({ request: { headers: req.headers } });
    r.cookies.delete(COOKIE);
    return r;
  }
  const pair = (await res.json()) as { accessToken: string; refreshToken: string; expiresIn: number };
  const v = seal({ ...s, accessToken: pair.accessToken, accessExpiresAt: new Date(Date.now() + pair.expiresIn * 1000), refreshToken: pair.refreshToken });
  req.cookies.set(COOKIE, v);
  const r = NextResponse.next({ request: { headers: req.headers } });
  r.cookies.set(COOKIE, v, COOKIE_OPTIONS);
  return r;
}

export const config = { matcher: ["/((?!_next/|favicon.ico).*)"] };
