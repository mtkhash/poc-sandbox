import { connection } from "next/server";
import createClient from "openapi-fetch";
import { QUERY } from "~/lib/api/client";
import type { paths } from "~/lib/api/schema";
import { GO_URL, goFetch } from "~/lib/api/go-fetch";
import { readSession } from "~/lib/session";

// ステップ4の実験: タイムライン1画面を、どこで組み立てるかで比べる。LAB=1 の時だけ開く
// GET /lab/timeline?mode=joined|serial|parallel|dedup|batch
type Mode = "joined" | "serial" | "parallel" | "dedup" | "batch";
type Item = { id: string; body: string; author?: { name: string; displayName: string }; likeCount?: number; likedByMe?: boolean };

export async function GET(req: Request) {
  // Cache Components では、GET の Route Handler もリクエストの情報を読む前の部分がビルドの時に作られ、
  // LAB が空のビルドで 404 が焼き付いた（ステップ5）。ここから先はリクエストごとに動かす
  await connection();
  if (process.env.LAB !== "1") return new Response(null, { status: 404 });
  const s = await readSession();
  if (!s) return new Response(null, { status: 401 });
  const mode = (new URL(req.url).searchParams.get("mode") ?? "joined") as Mode;

  // Go を呼んだ回数を数える
  let calls = 0;
  const go = createClient<paths>({
    baseUrl: GO_URL,
    headers: { Authorization: `Bearer ${s.accessToken}` },
    querySerializer: QUERY,
    fetch: (r: Request) => { calls++; return goFetch(r); }, // BFF の証明（day76 ステップ5）
  });

  const t0 = performance.now();
  let items: Item[] = [];
  let degraded = false;

  if (mode === "joined") {
    // Go が SQL の JOIN でまとめて返す（今の画面と同じ）
    const { data } = await go.GET("/timeline", { params: { query: { limit: 20 } } });
    items = data?.items ?? [];
  } else {
    const { data } = await go.GET("/parts/timeline", { params: { query: { limit: 20 } } });
    const entries = data?.items ?? [];
    const user = (id: string) => go.GET("/parts/users/{userId}", { params: { path: { userId: id } } }).then((r) => r.data);
    const like = (id: string) => go.GET("/parts/likes/{postId}", { params: { path: { postId: id } } }).then((r) => r.data);
    if (mode === "serial") {
      // 1件ずつ、人といいねを順に聞く（N+1 をそのまま書いた形）
      for (const e of entries) {
        const u = await user(e.authorId);
        const l = await like(e.id);
        items.push({ id: e.id, body: e.body, author: u, likeCount: l?.likeCount, likedByMe: l?.likedByMe });
      }
    } else if (mode === "parallel" || mode === "dedup") {
      // 全部を同時に聞く。dedup は、同じ人を1回だけ聞く
      const ids = mode === "dedup" ? [...new Set(entries.map((e) => e.authorId))] : entries.map((e) => e.authorId);
      const [us, ls] = await Promise.all([Promise.all(ids.map(user)), Promise.all(entries.map((e) => like(e.id)))]);
      const byId = new Map(us.filter((u) => u).map((u) => [u!.id, u!]));
      items = entries.map((e, i) => ({ id: e.id, body: e.body, author: byId.get(e.authorId), likeCount: ls[i]?.likeCount, likedByMe: ls[i]?.likedByMe }));
    } else {
      // まとめて聞く API を2つ、同時に（往復は「投稿」＋「人といいね」の2段）
      const authorIds = [...new Set(entries.map((e) => e.authorId))];
      const postIds = entries.map((e) => e.id);
      const [us, ls] = await Promise.all([
        authorIds.length ? go.GET("/parts/users", { params: { query: { ids: authorIds } } }) : null,
        postIds.length ? go.GET("/parts/likes", { params: { query: { ids: postIds } } }) : null,
      ]);
      // いいねの部品が落ちても、投稿と人だけで画面を出す（一部だけ欠けた画面）
      if (ls && !ls.data) degraded = true;
      const uById = new Map((us?.data ?? []).map((u) => [u.id, u]));
      const lById = new Map((ls?.data ?? []).map((l) => [l.postId, l]));
      items = entries.map((e) => ({ id: e.id, body: e.body, author: uById.get(e.authorId), likeCount: lById.get(e.id)?.likeCount, likedByMe: lById.get(e.id)?.likedByMe }));
    }
  }
  const ms = performance.now() - t0;
  return Response.json({
    mode, ms: Math.round(ms * 10) / 10, calls, items: items.length,
    authors: new Set(items.map((i) => i.author?.name)).size,
    withLikes: items.filter((i) => i.likeCount !== undefined).length,
    degraded,
  });
}
