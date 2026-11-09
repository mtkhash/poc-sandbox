import { token } from '@/lib/contact';

// B（静的なページ）はビルドの時の時刻しか埋められないので、開いた時にここから時刻と署名を取る（day54 ステップ6）
export async function GET() {
  return Response.json(token(), { headers: { 'access-control-allow-origin': 'http://localhost:5402', 'cache-control': 'no-store' } });
}
