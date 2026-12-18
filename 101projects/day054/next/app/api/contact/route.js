import { guardReason, sendContact } from '@/lib/contact';

// 問い合わせの受け口（day54 ステップ6）。C・D 自身のフォームと、B（静的なページ）のフォームから来る。
// 戻り先は送ってきたページの Origin が手元の 3 つの時だけ（外のサイトへは飛ばさない）
const ORIGINS = ['http://localhost:5402', 'http://localhost:5403', 'http://localhost:5404'];

export async function POST(request) {
  const origin = request.headers.get('origin');
  const base = ORIGINS.includes(origin) ? origin : '';
  const back = (q) => new Response(null, { status: 303, headers: { location: `${base}/contact/?${q}` } });
  const form = await request.formData();
  const ip = (request.headers.get('x-forwarded-for') ?? '').split(',')[0].trim() || 'unknown';
  const why = guardReason(form, ip);
  if (why) return back(`error=${why}`);
  const name = String(form.get('name') ?? '').trim(), email = String(form.get('email') ?? '').trim(), message = String(form.get('message') ?? '').trim();
  if (!name || !/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email) || !message || message.length > 2000) return back('error=invalid');
  try {
    await sendContact({ name, email, message });
    return back('sent=1');
  } catch {
    return back('error=mail');
  }
}
