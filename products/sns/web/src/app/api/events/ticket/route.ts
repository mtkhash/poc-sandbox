import { readSession } from "~/lib/session";

// WebSocket の切符（day56 ステップ3）。Next.js の Route Handler は Upgrade を受けられないので、ブラウザは edge から Go の /ws へ直につなぐ。
// Go は Cookie を見ないので、BFF が Cookie を確かめ、その人の JWT で Go から 30 秒・1回きりの切符をもらって渡す。トークン自体はブラウザに出さない
const goUrl = process.env.GO_API_URL ?? "http://127.0.0.1:8101";

export async function POST() {
  const s = await readSession();
  if (!s) return new Response(null, { status: 401 });
  const res = await fetch(`${goUrl}/events/tickets`, {
    method: "POST",
    headers: { Authorization: `Bearer ${s.accessToken}` },
    cache: "no-store",
  });
  if (res.status !== 201) return new Response(null, { status: res.status });
  return Response.json(await res.json(), { headers: { "Cache-Control": "no-store" } });
}
