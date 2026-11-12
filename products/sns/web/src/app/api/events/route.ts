import { readSession } from "~/lib/session";

// 自分宛ての知らせ（day56 ステップ1）。ブラウザの EventSource が Cookie 付きで開き、BFF が JWT に替えて Go の /events を開いたまま中継する。
// 中身は読まずに、Go の本文（ReadableStream）をそのまま返す。誰宛てかを決めるのは Go
const goUrl = process.env.GO_API_URL ?? "http://127.0.0.1:8101";

export async function GET(req: Request) {
  const s = await readSession();
  if (!s) return new Response(null, { status: 401 });
  // ?check=1 は、ログインが続いているかだけを答える（day56 ステップ6）。EventSource は 401 と 502 を区別できない（どちらも CLOSED）ので、
  // 画面は開き直す前にここを聞き、401 ならやめる
  if (new URL(req.url).searchParams.has("check")) return new Response(null, { status: 204 });
  const headers0: Record<string, string> = { Authorization: `Bearer ${s.accessToken}`, Accept: "text/event-stream" };
  // 張り直しの時に EventSource が付ける「最後に受けた番号」を Go に渡す（day56 ステップ2）。渡さないと、切れていた間の分が出し直されない。
  // 新しく開く EventSource は Last-Event-ID のヘッダーを自分で付けられない（API に口がない）。代表のタブが替わった時（day56 ステップ6）は、
  // 前の代表が受けた番号を ?after= で受け、Go への Last-Event-ID に替える。ブラウザ自身の張り直しのヘッダーの方が新しいので、そちらを先に使う
  const after = new URL(req.url).searchParams.get("after");
  const lastId = req.headers.get("last-event-id") ?? (after && /^\d{1,18}$/.test(after) ? after : null);
  if (lastId) headers0["Last-Event-ID"] = lastId;
  const upstream = await fetch(`${goUrl}/events`, {
    headers: headers0,
    signal: req.signal, // ブラウザが閉じたら、Go への接続も閉じる
    cache: "no-store",
  });
  if (!upstream.ok || !upstream.body) return new Response(null, { status: upstream.status });
  // 溜めない印（day56 ステップ1）。edge の nginx は印がなくても溜めなかったが、前に gzip などの中継を置いた時のために付ける
  const headers = { "Content-Type": "text/event-stream", "Cache-Control": "no-cache, no-transform", "X-Accel-Buffering": "no" };
  return new Response(upstream.body, { headers });
}
