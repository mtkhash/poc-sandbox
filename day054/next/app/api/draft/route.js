import { timingSafeEqual } from 'node:crypto';
import { draftMode } from 'next/headers';
import { redirect } from 'next/navigation';

// 下書きのプレビューの入口（day54 ステップ2）。CMS の「プレビュー」ボタンが、合言葉と見たい記事の path を付けて開く。
// 合っていれば Draft Mode の Cookie（__prerender_bypass）を付けて、その記事へ飛ばす。Cookie のある人だけ作り置きを通らない
export async function GET(request) {
  const url = new URL(request.url);
  const secret = Buffer.from(url.searchParams.get('secret') ?? '');
  const expected = Buffer.from(process.env.PREVIEW_SECRET ?? '');
  if (!expected.length || secret.length !== expected.length || !timingSafeEqual(secret, expected)) {
    return new Response('forbidden', { status: 403 });
  }
  const path = url.searchParams.get('path') ?? '/';
  if (!/^\/(news|ir)\/[a-z0-9-]{1,64}\/$/.test(path)) return new Response('bad path', { status: 400 });   // 外のサイトへは飛ばさない
  (await draftMode()).enable();
  redirect(path);
}
