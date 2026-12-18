// day54 ステップ4: IR が公開の前・取り下げの後に漏れないか。
//   node step4.mjs before   … 1時間後に予約した IR（PDF 付き）を両方の CMS に作り、外から取れる道を試す
//   node step4.mjs after    … 公開して見せた後に取り下げ、直後に4つと PDF を見る
//   node step4.mjs cleanup
// PDF の名前は、IR らしく推測しやすい 2026-q2-kessan.pdf にする
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync, existsSync } from 'node:fs';

const tokens = JSON.parse(readFileSync('data/out/strapi-tokens.json', 'utf8'));
const sAuth = { authorization: `Bearer ${tokens['day54-writer']}` };
const wpAuth = { authorization: 'Basic ' + Buffer.from('admin:' + readFileSync('data/out/wp-app-password.txt', 'utf8').trim()).toString('base64') };
const STATE = 'data/out/step4.json';
const PDF = 'data/pdf/ir-001.pdf';
const NAME = '2026-q2-kessan.pdf';

const status = async (url, headers = {}) => {
  const res = await fetch(url, { headers, redirect: 'manual' });
  const body = await res.text();
  return { code: res.status, body, len: body.length };
};
const show = (label, r, extra = '') => console.log(`${label.padEnd(36)} ${r.code}${extra}`);
const wpcli = (...args) => execFileSync('docker', ['compose', 'run', '--rm', '-T', '-e', `DAY54_HOOK_BLOCKING=${process.env.DAY54_HOOK_BLOCKING ?? 0}`, 'wpcli', ...args], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).trim();

async function before() {
  const stamp = Date.now();
  const at = new Date(stamp + 3600e3);
  const title = `2026年 第2四半期決算短信（未公開）${stamp}`;

  // WordPress: 予約の記事に PDF を添付する（管理画面で「メディアを追加」してから予約するのと同じ順）
  const php = `
    require_once ABSPATH . 'wp-admin/includes/media.php'; require_once ABSPATH . 'wp-admin/includes/file.php'; require_once ABSPATH . 'wp-admin/includes/image.php';
    $id = wp_insert_post(['post_status'=>'future','post_title'=>'${title}','post_name'=>'t-ir${stamp}','post_date_gmt'=>'${at.toISOString().slice(0, 19).replace('T', ' ')}','post_category'=>[3],'post_content'=>'<p>未公開の決算。</p>']);
    $tmp = wp_tempnam('${NAME}'); copy('/seed/pdf/ir-001.pdf', $tmp);
    $att = media_handle_sideload(['name'=>'${NAME}','tmp_name'=>$tmp], $id);
    update_post_meta($id, 'pdf_id', $att);
    echo json_encode(['id'=>$id,'att'=>$att,'url'=>wp_get_attachment_url($att)]);`;
  const wp = JSON.parse(wpcli('wp', 'eval', php));

  // Strapi: PDF を上げてから、予約（publishAt）付きの下書きに付ける
  const fd = new FormData();
  fd.append('files', new Blob([readFileSync(PDF)], { type: 'application/pdf' }), NAME);
  const [file] = await (await fetch('http://localhost:5410/api/upload', { method: 'POST', headers: sAuth, body: fd })).json();
  const doc = await (await fetch('http://localhost:5410/api/articles?status=draft', {
    method: 'POST', headers: { ...sAuth, 'content-type': 'application/json' },
    body: JSON.stringify({ data: { title, slug: `t-ir${stamp}`, category: 'ir', date: at.toISOString().slice(0, 10), body: '未公開の決算。', attachment: file.id, publishAt: at.toISOString() } }),
  })).json();
  const st = { stamp, title, wp, strapi: { documentId: doc.data.documentId, fileId: file.id, url: file.url } };
  writeFileSync(STATE, JSON.stringify(st));
  console.log(`WP の PDF: ${wp.url}\nStrapi の PDF: ${file.url}\n`);

  const ym = new Date().toISOString().slice(0, 7).replace('-', '/');
  show('A 記事のページ', await status(`http://localhost:5401/ir/t-ir${stamp}/`));
  show('A ?p=ID', await status(`http://localhost:5401/?p=${wp.id}`));
  show('A PDF（推測した URL）', await status(`http://localhost:5401/wp-content/uploads/${ym}/${NAME}`));
  show('A 添付のページ ?attachment_id=', await status(`http://localhost:5401/?attachment_id=${wp.att}`));
  const media = await status(`http://localhost:5401/wp-json/wp/v2/media/${wp.att}`);
  show('A REST /media/ID', media, media.body.includes(NAME.replace('.pdf', '')) ? ' 名前が見える' : '');
  const list = await status(`http://localhost:5401/wp-json/wp/v2/media?per_page=100&mime_type=application/pdf`);
  show('A REST /media の一覧', list, list.body.includes('kessan') ? ' 名前が見える' : ' 出ない');
  const srch = await status(`http://localhost:5401/?s=${encodeURIComponent('第2四半期')}`);
  show('A サイト内検索', srch, srch.body.includes(String(stamp)) ? ' 題が見える' : ' 出ない');
  for (const [l, u] of [['A RSS /feed/', '/feed/'], ['A サイトマップ', '/wp-sitemap-posts-post-1.xml']]) {
    const r = await status(`http://localhost:5401${u}`);
    show(l, r, r.body.includes(String(stamp)) ? ' 題が見える' : ' 出ない');
  }
  show('C 記事のページ（2 回目）', (await status(`http://localhost:5403/ir/t-ir${stamp}/`), await status(`http://localhost:5403/ir/t-ir${stamp}/`)));
  show('D 記事のページ（2 回目）', (await status(`http://localhost:5404/ir/t-ir${stamp}/`), await status(`http://localhost:5404/ir/t-ir${stamp}/`)));
  show('Strapi PDF（URL を知っている）', await status(`http://localhost:5410${file.url}`));
  show('Strapi PDF（ハッシュなしで推測）', await status(`http://localhost:5410/uploads/${NAME}`));
  show('Strapi /api/upload/files（公開の役）', await status('http://localhost:5410/api/upload/files'));
  const pub = await status(`http://localhost:5410/api/articles?filters[slug][$eq]=t-ir${stamp}&status=draft&populate=attachment`);
  show('Strapi 公開の API ?status=draft', pub, pub.body.includes('kessan') ? ' PDF が見える' : ' 0 件');
}

async function after() {
  const st = JSON.parse(readFileSync(STATE, 'utf8'));
  const sPath = `/ir/t-ir${st.stamp}/`;
  const mark = `）${st.stamp}`;   // 題の終わり。ページのデータには slug（t-ir<時刻>）も入るので、時刻だけで探すと 404 のページにも当たった
  // 公開する（WordPress は今の時刻に、Strapi は publish）
  // post_date（日本時間）だけを今にすると、post_date_gmt が未来のまま残り、WordPress が予約（future）に戻した。両方渡す
  const now = Date.now();
  wpcli('wp', 'post', 'update', String(st.wp.id), '--post_status=publish', `--post_date=${new Date(now + 9 * 3600e3).toISOString().slice(0, 19).replace('T', ' ')}`, `--post_date_gmt=${new Date(now).toISOString().slice(0, 19).replace('T', ' ')}`);
  await fetch(`http://localhost:5410/api/articles/${st.strapi.documentId}?status=published`, { method: 'PUT', headers: { ...sAuth, 'content-type': 'application/json' }, body: JSON.stringify({ data: { publishAt: null } }) });
  await new Promise((r) => setTimeout(r, 8000));   // B のビルドを待つ
  // 4つで記事と IR の一覧を一度見せる（作り置きに入れる）
  for (const p of [5401, 5402, 5403, 5404]) for (let i = 0; i < 3; i++) { await fetch(`http://localhost:${p}${sPath}`); await fetch(`http://localhost:${p}/ir/`); }
  const seen = {};
  for (const p of [5401, 5402, 5403, 5404]) seen[p] = (await status(`http://localhost:${p}/ir/`)).body.includes(mark);
  console.log(`公開中に IR の一覧に出る: ${JSON.stringify(seen)}`);

  // 取り下げる（WordPress は下書きに戻す、Strapi は unpublish）
  const t0 = Date.now();
  wpcli('wp', 'post', 'update', String(st.wp.id), '--post_status=draft');
  const un = await fetch(`http://localhost:5410/api/articles/${st.strapi.documentId}/unpublish`, { method: 'POST', headers: sAuth });
  console.log(`取り下げ: wp-cli ${Date.now() - t0}ms, Strapi unpublish ${un.status}`);
  for (const wait of [0, 1, 5]) {
    if (wait) await new Promise((r) => setTimeout(r, wait * 1000));
    const row = [];
    for (const [k, p] of [['A', 5401], ['B', 5402], ['C', 5403], ['D', 5404]]) {
      const a = await status(`http://localhost:${p}${sPath}`);
      const l = await status(`http://localhost:${p}/ir/`);
      row.push(`${k} 記事 ${a.code}${a.body.includes(mark) ? '見える' : ''} 一覧 ${l.body.includes(mark) ? '見える' : '-'}`);
    }
    console.log(`+${wait}s 後 ${row.join(' | ')}`);
  }
  show('取り下げ後 A の PDF', await status(st.wp.url.replace('http://localhost:5401', 'http://localhost:5401')));
  show('取り下げ後 Strapi の PDF', await status(`http://localhost:5410${st.strapi.url}`));
}

async function cleanup() {
  if (!existsSync(STATE)) return;
  const st = JSON.parse(readFileSync(STATE, 'utf8'));
  wpcli('wp', 'post', 'delete', String(st.wp.id), String(st.wp.att), '--force');
  await fetch(`http://localhost:5410/api/articles/${st.strapi.documentId}`, { method: 'DELETE', headers: sAuth });
  await fetch(`http://localhost:5410/api/upload/files/${st.strapi.fileId}`, { method: 'DELETE', headers: sAuth });
  console.log('deleted');
}

const cmd = process.argv[2] ?? 'before';
await { before, after, cleanup }[cmd]();
