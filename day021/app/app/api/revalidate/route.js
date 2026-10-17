import { timingSafeEqual } from 'node:crypto';
import { revalidateTag } from 'next/cache';

// DB のトリガー（pg_net）から呼ばれる受け口。Server Action を通らない書き込みでも、作り置きを捨てる。
// 外から誰でも叩けるので、合言葉で確かめる（知られると、作り置きを捨て続けて毎回 DB を読ませる攻撃ができる）
export async function POST(request) {
  const secret = Buffer.from(request.headers.get('x-revalidate-secret') ?? '');
  const expected = Buffer.from(process.env.REVALIDATE_SECRET ?? '');
  if (!expected.length || secret.length !== expected.length || !timingSafeEqual(secret, expected)) {
    return Response.json({ error: 'forbidden' }, { status: 403 });
  }
  const { op, ids } = await request.json().catch(() => ({}));
  // Route Handler では updateTag は使えない。revalidateTag に expire: 0 を渡して、すぐ期限切れにする
  // （'max' だと、次の1回は古いものを返しながら裏で作り直す）
  const tags = !Array.isArray(ids) ? ['posts']
    : [...(op === 'INSERT' ? ['posts:latest'] : []), ...ids.filter(Number.isSafeInteger).map((id) => `post:${id}`)];
  for (const tag of tags) revalidateTag(tag, { expire: 0 });
  return Response.json({ revalidated: tags.length });
}
