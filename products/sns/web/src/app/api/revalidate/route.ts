import { timingSafeEqual } from "node:crypto";
import { revalidateTag } from "next/cache";

// Go から「この札の作り置きを消して」と知らせを受ける（ステップ5）。BFF を通らずに Go のデータが変わった時のため。
// 誰でも呼べると、作り置きを消し続けて Go に負荷をかけられるので、Go と共有する値で確かめる
const secret = Buffer.from(process.env.REVALIDATE_SECRET ?? "");

export async function POST(req: Request) {
  const got = Buffer.from(req.headers.get("authorization")?.replace(/^Bearer /, "") ?? "");
  if (secret.length === 0 || got.length !== secret.length || !timingSafeEqual(got, secret)) {
    return new Response(null, { status: 401 });
  }
  const body = (await req.json().catch(() => null)) as { tags?: unknown } | null;
  const tags = Array.isArray(body?.tags) ? body.tags.filter((t): t is string => typeof t === "string" && /^(user|posts):[A-Za-z0-9_-]{1,30}$/.test(t)) : [];
  // { expire: 0 }: 古いものを出さず、次のリクエストで作り直す（Server Action の外なので updateTag は使えない）
  for (const t of tags) revalidateTag(t, { expire: 0 });
  return Response.json({ revalidated: tags });
}
