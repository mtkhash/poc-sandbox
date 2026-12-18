// day71 ステップ4: ブラウザ（connect-es）から、day14・day70 と同じ画面のデータを取る。
// 画面（:5173）と API（中継 :8171 → :8071）は別のオリジンなので、CORS とプリフライトが効く。
// Playwright（../step4.mjs）が window の関数を呼んで測る。
import { createClient, ConnectError, type Transport } from "@connectrpc/connect";
import { createConnectTransport, createGrpcWebTransport } from "@connectrpc/connect-web";
import { BoardService } from "./gen/board/v1/board_pb";

const baseUrl = "http://127.0.0.1:8171";

function transport(mode: string): Transport {
  switch (mode) {
    case "post": // A: connect-es の既定（POST + JSON）
      return createConnectTransport({ baseUrl });
    case "get": // B: NO_SIDE_EFFECTS のメソッドは GET（版も中身も URL に入る）
      return createConnectTransport({ baseUrl, useHttpGet: true });
    case "grpcweb": // C: gRPC-Web（protobuf）
      return createGrpcWebTransport({ baseUrl });
    default:
      throw new Error(mode);
  }
}

// 画面: 投稿20件 → 各投稿のコメント3件（21本）
async function screen(mode: string) {
  const c = createClient(BoardService, transport(mode));
  const t0 = performance.now();
  const { posts } = await c.listPosts({ pageSize: 20 });
  const comments = await Promise.all(posts.map((p) => c.listComments({ postId: p.id, pageSize: 3 })));
  const ms = performance.now() - t0;
  const view = posts.map((p, i) => [p.title, p.authorName, comments[i].comments.map((x) => x.body)]);
  return { ms, posts: posts.length, comments: comments.reduce((n, r) => n + r.comments.length, 0), view: JSON.stringify(view) };
}

// サーバーストリーム: 最初の1件が届くまで待つ（届いたら題を返す）
async function watchFirst(mode: string, timeoutMs: number) {
  const c = createClient(BoardService, transport(mode));
  const ac = new AbortController();
  const timer = setTimeout(() => ac.abort(), timeoutMs);
  try {
    for await (const res of c.watchPosts({}, { signal: ac.signal })) {
      return { ok: true, title: res.post?.title };
    }
    return { ok: false, error: "ended" };
  } catch (e) {
    return { ok: false, error: String(ConnectError.from(e).message) };
  } finally {
    clearTimeout(timer);
    ac.abort();
  }
}

// 双方向: 1通送って1通受ける
async function bidi(mode: string, postId: string) {
  const c = createClient(BoardService, transport(mode));
  async function* reqs() {
    yield { comment: { postId, body: "browser bidi", authorName: "browser" } };
  }
  try {
    for await (const res of c.commentStream(reqs())) {
      return { ok: true, body: res.comment?.body };
    }
    return { ok: false, error: "ended" };
  } catch (e) {
    return { ok: false, error: String(ConnectError.from(e).message) };
  }
}

Object.assign(window, { screen, watchFirst, bidi });
document.getElementById("out")!.textContent = "ready";
