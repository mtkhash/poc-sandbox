// 4つの構成に同じ記事を入れるための種のデータ（ステップ1）。決まった乱数なので、何度作っても同じになる。
// ニュース 100 本・IR 20 本（IR は PDF 付き）。会社は架空（Example Holdings）。
// 出力: data/seed.json（記事）・data/pdf/*.pdf（IR の添付）
import { mkdirSync, writeFileSync } from 'node:fs';

let s = 54;
const rnd = () => ((s = (s * 1103515245 + 12345) % 2 ** 31) / 2 ** 31);
const pick = (a) => a[Math.floor(rnd() * a.length)];

const topics = ['新製品', '工場', '採用', '展示会', '提携', 'サステナビリティ', '受賞', '社長交代', 'サービス終了', '拠点の移転'];
const words = ['当社は', 'このたび', '品質', 'お客さま', '向上', '計画', '地域', '技術', '開発', '生産', '提供', '開始', '予定', 'しました', 'します', '引き続き', '取り組み', '体制', '強化', '社会'];
const sentence = () => Array.from({ length: 8 + Math.floor(rnd() * 10) }, () => pick(words)).join('') + '。';
const paragraphs = () => Array.from({ length: 4 + Math.floor(rnd() * 4) }, () => Array.from({ length: 3 + Math.floor(rnd() * 3) }, sentence).join(''));

const day = (i, n, from) => new Date(Date.UTC(2024, 10, 1) + Math.floor((i / n) * 730 + from) * 86400e3).toISOString().slice(0, 10);

const articles = [];
for (let i = 0; i < 100; i++) {
  articles.push({ category: 'news', slug: `news-${String(i + 1).padStart(3, '0')}`, date: day(i, 100, 0), title: `${pick(topics)}についてのお知らせ（${i + 1}）`, paragraphs: paragraphs() });
}
const ir = ['決算短信', '決算説明資料', '有価証券報告書', '株主総会招集通知', '業績予想の修正'];
mkdirSync('data/pdf', { recursive: true });
for (let i = 0; i < 20; i++) {
  const slug = `ir-${String(i + 1).padStart(3, '0')}`;
  const title = `${2024 + Math.floor(i / 8)}年 ${ir[i % ir.length]}（${i + 1}）`;
  articles.push({ category: 'ir', slug, date: day(i, 20, 3), title, paragraphs: paragraphs().slice(0, 2), pdf: `${slug}.pdf` });
  writeFileSync(`data/pdf/${slug}.pdf`, pdf(`Example Holdings IR ${slug}`));
}
writeFileSync('data/seed.json', JSON.stringify(articles, null, 1));
console.log(`articles=${articles.length} (news=100, ir=20)`);

// 1ページだけの最小の PDF（日本語のフォントを埋めないので、本文は英字）。決算資料らしく 200KB ほどに膨らませる
function pdf(text) {
  const pad = '%' + 'x'.repeat(98) + '\n';
  const objs = [
    '<< /Type /Catalog /Pages 2 0 R >>',
    '<< /Type /Pages /Kids [3 0 R] /Count 1 >>',
    '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>',
    null,
    '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>',
  ];
  const stream = `BT /F1 24 Tf 72 760 Td (${text}) Tj ET`;
  objs[3] = `<< /Length ${stream.length} >>\nstream\n${stream}\nendstream`;
  let out = '%PDF-1.4\n' + pad.repeat(2000);
  const offs = [];
  objs.forEach((o, i) => { offs.push(out.length); out += `${i + 1} 0 obj\n${o}\nendobj\n`; });
  const xref = out.length;
  out += `xref\n0 ${objs.length + 1}\n0000000000 65535 f \n` + offs.map((o) => `${String(o).padStart(10, '0')} 00000 n \n`).join('');
  out += `trailer\n<< /Size ${objs.length + 1} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`;
  return out;
}
