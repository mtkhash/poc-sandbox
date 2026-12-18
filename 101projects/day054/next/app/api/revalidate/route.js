import { timingSafeEqual } from 'node:crypto';
import { revalidateTag } from 'next/cache';

// CMS の Webhook から呼ばれ、作り置きを捨てる（day21 の受け口と同じ。day54 ステップ1 では、初回の速さを測るために使う）
export async function POST(request) {
  const secret = Buffer.from(request.headers.get('x-revalidate-secret') ?? '');
  const expected = Buffer.from(process.env.REVALIDATE_SECRET ?? '');
  if (!expected.length || secret.length !== expected.length || !timingSafeEqual(secret, expected)) {
    return Response.json({ error: 'forbidden' }, { status: 403 });
  }
  revalidateTag('articles', { expire: 0 });
  return Response.json({ revalidated: 'articles' });
}
