import 'server-only';
import { createHmac, timingSafeEqual } from 'node:crypto';
import { readFileSync } from 'node:fs';
import nodemailer from 'nodemailer';

// 問い合わせ（day54 ステップ6）。A の mu-plugins/day54-contact.php と同じ対策と同じ2通。保存はしない（メールだけ）
const SECRET = process.env.CONTACT_SECRET ?? '';
export const token = (ts = Math.floor(Date.now() / 1000)) => ({ ts, sig: createHmac('sha256', SECRET).update(String(ts)).digest('hex') });

const hits = new Map();   // IP → [時刻]。1台の中だけの数（day34 の Redis にしないと台をまたげない）
export function guardReason(form, ip) {
  if (process.env.DAY54_SPAM_GUARD !== '1') return null;
  if ((form.get('website') ?? '') !== '') return 'honeypot';
  const ts = Number(form.get('ts'));
  const sig = Buffer.from(String(form.get('sig') ?? ''));
  const want = Buffer.from(token(ts).sig);
  if (!Number.isSafeInteger(ts) || sig.length !== want.length || !timingSafeEqual(sig, want)) return 'token';
  const age = Date.now() / 1000 - ts;
  if (age < 3) return 'too-fast';
  if (age > 3600) return 'expired';
  const now = Date.now();
  const recent = (hits.get(ip) ?? []).filter((t) => now - t < 600e3);
  if (recent.length >= 5) return 'rate-limit';
  hits.set(ip, [...recent, now]);
  return null;
}

const transport = nodemailer.createTransport({
  host: 'mailpit', port: 1025, secure: false, ignoreTLS: true,
  ...(process.env.DAY54_DKIM === '1' && { dkim: { domainName: 'corp.test', keySelector: 'd54', privateKey: readFileSync('/out/dkim.pem', 'utf8') } }),
});
const FROM = process.env.DAY54_MAIL_FROM || 'noreply@corp.test';

export async function sendContact({ name, email, message }) {
  await transport.sendMail({ from: `Example Holdings <${FROM}>`, to: 'info@corp.test', replyTo: email, subject: `問い合わせ: ${name}`, text: `名前: ${name}\nメール: ${email}\n\n${message}` });
  await transport.sendMail({ from: `Example Holdings <${FROM}>`, to: email, subject: 'お問い合わせを受け付けました', text: `${name} 様\n\nお問い合わせを受け付けました。\n\nExample Holdings` });
}
