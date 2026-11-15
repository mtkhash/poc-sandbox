import { readSession } from "~/lib/session";

// 自分宛ての知らせ（day56 ステップ1）。ブラウザの EventSource が Cookie 付きで開き、BFF が JWT に替えて Go の /events を開いたまま中継する。
// 中身は読まずに、Go の本文をそのまま流す。誰宛てかを決めるのは Go
const goUrl = process.env.GO_API_URL ?? "http://127.0.0.1:8101";

// 止める時に、中継している SSE を閉じる（day59 ステップ3）。
// Next.js の server.js は SIGTERM で server.close()（受付をやめ、処理中を待つ）してから終わる。SSE は返さない要求なので、
// 閉じないと待ち続け、Docker の stop_grace_period（既定 10 秒）で SIGKILL される。Next.js の SIGTERM の処理は残し、横に足すだけ。
// 閉じられた EventSource は、隣の台へ Last-Event-ID 付きで張り直す。LAB_WEB_SHUTDOWN=plain（実験用）で、直す前の動きに戻す
type Shutdown = { closing: boolean; open: Set<() => void> };
const KEY = Symbol.for("sns.events.shutdown");
const g = globalThis as typeof globalThis & { [KEY]?: Shutdown };
// ルートのモジュールが2回読まれても、登録は1回だけにする
const sd: Shutdown = (g[KEY] ??= (() => {
  const s: Shutdown = { closing: false, open: new Set() };
  if (process.env.LAB_WEB_SHUTDOWN !== "plain") {
    process.on("SIGTERM", () => {
      s.closing = true;
      const n = s.open.size;
      for (const close of s.open) close();
      console.log(JSON.stringify({ msg: "長い接続を閉じました", streams: n }));
    });
  }
  return s;
})());

export async function GET(req: Request) {
  // 止める途中に届いた分は断る。EventSource は少し待って張り直し、edge が隣の台に振る
  if (sd.closing) return new Response(null, { status: 503 });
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
  const ac = new AbortController();
  const upstream = await fetch(`${goUrl}/events`, {
    headers: headers0,
    signal: AbortSignal.any([req.signal, ac.signal]), // ブラウザが閉じた・止める時は、Go への接続も閉じる
    cache: "no-store",
  });
  if (!upstream.ok || !upstream.body) return new Response(null, { status: upstream.status });
  // Go の本文を1つずつ写す。止める時はこちらから本文を正しく終わらせる（途中で切れた形にしない）
  const reader = upstream.body.getReader();
  let close = () => {};
  const body = new ReadableStream<Uint8Array>({
    start(c) {
      close = () => {
        sd.open.delete(close);
        try {
          c.close();
        } catch {}
        ac.abort();
      };
      sd.open.add(close);
    },
    async pull(c) {
      try {
        const { done, value } = await reader.read();
        if (done) close();
        else c.enqueue(value);
      } catch {
        close();
      }
    },
    cancel() {
      close();
    },
  });
  // 溜めない印（day56 ステップ1）。edge の nginx は印がなくても溜めなかったが、前に gzip などの中継を置いた時のために付ける
  const headers = { "Content-Type": "text/event-stream", "Cache-Control": "no-cache, no-transform", "X-Accel-Buffering": "no" };
  return new Response(body, { headers });
}
