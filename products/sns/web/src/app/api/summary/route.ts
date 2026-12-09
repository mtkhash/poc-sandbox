import { GO_URL, goFetch } from "~/lib/api/go-fetch";
import { readSession } from "~/lib/session";

// タイムラインの要約を、できた所から流す（day67 ステップ2）。画面の fetch が Cookie 付きで POST し、BFF が JWT に替えて
// Go の /timeline/summary/stream を呼び、本文を読まずにそのまま写す（/api/events と同じ形）。Claude を呼ぶのも、何を見せるかも Go
const goUrl = GO_URL;
// Server Action は Next.js が Origin を確かめるが、Route Handler は自分で確かめる。Cookie は SameSite=Lax なので
// 別のサイトの POST には付かないが、同じサイトの別のオリジン（別のポート）からは付く
const appOrigin = new URL(process.env.APP_URL ?? "http://localhost:8100").origin;

export async function POST(req: Request) {
  if (req.headers.get("origin") !== appOrigin) return new Response(null, { status: 403 });
  const s = await readSession();
  if (!s) return new Response(null, { status: 401 });
  const { question } = (await req.json().catch(() => ({}))) as { question?: unknown };
  const q = typeof question === "string" ? question.trim() : "";
  const upstream = await goFetch(`${goUrl}/timeline/summary/stream`, {
    method: "POST",
    headers: { Authorization: `Bearer ${s.accessToken}`, "Content-Type": "application/json", Accept: "text/event-stream" },
    body: JSON.stringify(q ? { question: q } : {}),
    signal: req.signal, // 画面が閉じたら Go への接続も閉じる（Go の ctx が取り消され、Claude への接続も閉じる）
    cache: "no-store",
  });
  if (!upstream.ok || !upstream.body) {
    // 流し始める前の失敗（503・400 など）は、problem の JSON をそのまま返す
    return new Response(await upstream.text(), { status: upstream.status, headers: { "Content-Type": "application/problem+json" } });
  }
  // 溜めない印。外しても edge・Next.js は溜めなかったが、no-transform がないと Next.js が gzip で包んだ（day67 ステップ2。件ごとには届いた）
  const headers = { "Content-Type": "text/event-stream", "Cache-Control": "no-cache, no-transform", "X-Accel-Buffering": "no" };
  return new Response(upstream.body, { headers });
}
