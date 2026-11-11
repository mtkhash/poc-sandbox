import { readSession } from "~/lib/session";

// 自分宛ての知らせ（day56 ステップ1）。ブラウザの EventSource が Cookie 付きで開き、BFF が JWT に替えて Go の /events を開いたまま中継する。
// 中身は読まずに、Go の本文（ReadableStream）をそのまま返す。誰宛てかを決めるのは Go
const goUrl = process.env.GO_API_URL ?? "http://127.0.0.1:8101";

export async function GET(req: Request) {
  const s = await readSession();
  if (!s) return new Response(null, { status: 401 });
  const upstream = await fetch(`${goUrl}/events`, {
    headers: { Authorization: `Bearer ${s.accessToken}`, Accept: "text/event-stream" },
    signal: req.signal, // ブラウザが閉じたら、Go への接続も閉じる
    cache: "no-store",
  });
  if (!upstream.ok || !upstream.body) return new Response(null, { status: upstream.status });
  const headers: Record<string, string> = { "Content-Type": "text/event-stream" };
  // 実験用（ステップ1）。LAB_SSE=raw なら、溜めない印を付けずに返す（前の nginx が溜めるかを見る）
  if (process.env.LAB_SSE !== "raw") {
    headers["Cache-Control"] = "no-cache, no-transform";
    headers["X-Accel-Buffering"] = "no";
  }
  return new Response(upstream.body, { headers });
}
