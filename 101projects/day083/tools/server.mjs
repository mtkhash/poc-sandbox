// day83: メディア・ASP・広告主の 3 役を、1 本の HTTPS のサーバーで配る（Host ヘッダーで分ける）。
//   https://media.test  メディア（記事と広告のリンク）
//   https://asp.test    ASP（クリックの台帳・タグ・ピクセル・ポストバック）
//   https://shop.test   広告主（LP・購入・購入完了）
// ブラウザは 127.0.0.1:8080 のプロキシ（CONNECT を 8443 につなぐ）を通す。台帳は http://127.0.0.1:8081/ledger で読む。
import { createServer as https } from 'node:https';
import { createServer as http } from 'node:http';
import { connect } from 'node:net';
import { readFileSync } from 'node:fs';

const DAY = 86400;
const ledger = { clicks: {}, conversions: [], rejected: [] };
let seq = 0;

const cookies = (req) => Object.fromEntries((req.headers.cookie ?? '').split(/;\s*/).filter(Boolean).map((c) => [c.slice(0, c.indexOf('=')), c.slice(c.indexOf('=') + 1)]));
const html = (res, body, headers = {}) => { res.writeHead(200, { 'content-type': 'text/html; charset=utf-8', ...headers }); res.end(`<!doctype html><meta charset="utf-8">${body}`); };
const gif = Buffer.from('R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7', 'base64');

// ASP が成果を台帳に付ける。click_id が台帳にあればメディアにつながる
// DEDUPE=1 の時は、同じ方式・同じ注文の 2 回目を捨てる（ステップ4）
const DEDUPE = process.env.DEDUPE === '1';
const CLICK_GUARD = process.env.CLICK_GUARD === '1';
function convert(method, order, cid, extra = {}) {
  if (DEDUPE && ledger.conversions.some((c) => c.method === method && c.order === order)) return;
  const click = cid && ledger.clicks[cid];
  ledger.conversions.push({ method, order, cid: cid ?? null, media: click?.media ?? null, ...extra });
}

const sites = {
  // ?v=1 表示も rel もなし（既定）、?v=2 「PR」の表示＋rel="sponsored"、?v=3 さらに noreferrer（ステップ5）
  'media.test': (req, res, url) => {
    const v = url.searchParams.get('v') ?? '1';
    const label = v === '1' ? '' : '<p class="pr">PR　この記事はアフィリエイト広告を利用しています</p>';
    const rel = { 1: '', 2: ' rel="sponsored"', 3: ' rel="sponsored noreferrer"' }[v];
    html(res, `<html lang="ja"><title>コーヒー豆の選び方</title><meta name="description" content="焙煎の深さと産地で味がどう変わるか"><meta name="viewport" content="width=device-width, initial-scale=1">${label}<h1>コーヒー豆の選び方</h1><p>おすすめの豆: <a id="ad" href="https://asp.test/click?m=M1&ad=A1"${rel}>お店で見る</a></p>`);
  },
  // 不正なメディア: 見えない画像で ASP のクリックの URL を踏ませる（クッキースタッフィング、ステップ4）
  'media2.test': (req, res, url) => {
    html(res, `<h1>豆の話</h1><p>広告のリンクはない</p><img src="https://asp.test/click?m=M2&ad=A1" width="0" height="0" alt="">`);
  },
  'asp.test': (req, res, url) => {
    if (url.pathname === '/click') {
      // CLICK_GUARD=1 の時は、上の画面の移動（Sec-Fetch-Dest: document）以外をクリックとして数えない（ステップ4）
      const dest = req.headers['sec-fetch-dest'];
      if (CLICK_GUARD && dest !== 'document') {
        ledger.rejected.push({ media: url.searchParams.get('m'), dest });
        res.writeHead(204); return res.end();
      }
      const cid = `c${++seq}`;
      ledger.clicks[cid] = { media: url.searchParams.get('m'), ad: url.searchParams.get('ad'), referer: req.headers.referer ?? null };
      res.writeHead(302, {
        location: `https://shop.test/lp?click_id=${cid}`,
        // (a) ASP 自身の cookie。購入完了のページから見るとサードパーティ
        'set-cookie': `asp_click=${cid}; Path=/; Max-Age=${30 * DAY}; SameSite=None; Secure`,
      });
      return res.end();
    }
    if (url.pathname === '/tag.js') {
      // (b) お店のページに貼る ASP の JS。URL の click_id をお店のドメインの cookie に書き、購入完了で読む
      res.writeHead(200, { 'content-type': 'text/javascript' });
      return res.end(`
        const q = new URLSearchParams(location.search);
        if (q.get('click_id')) document.cookie = 'asp_cid=' + q.get('click_id') + '; Path=/; Max-Age=${30 * DAY}; Secure; SameSite=Lax';
        const order = document.querySelector('[data-order]')?.dataset.order;
        if (order) {
          const cid = document.cookie.match(/(?:^|; )asp_cid=([^;]*)/)?.[1] ?? '';
          const img = new Image(); img.src = 'https://asp.test/px?method=b&order=' + order + '&cid=' + cid; document.body.append(img);
        }`);
    }
    if (url.pathname === '/px') {
      const method = url.searchParams.get('method');
      const order = url.searchParams.get('order');
      if (method === 'a') convert('a', order, cookies(req).asp_click, { cookieHeader: !!req.headers.cookie });
      if (method === 'b') convert('b', order, url.searchParams.get('cid') || null);
      res.writeHead(200, { 'content-type': 'image/gif', 'cache-control': 'no-store' });
      return res.end(gif);
    }
    res.writeHead(404); res.end();
  },
  'shop.test': (req, res, url) => {
    if (url.pathname === '/lp' || url.pathname === '/') {
      const cid = url.searchParams.get('click_id');
      // (c) お店のサーバーが自分のドメインの cookie に書く（HttpOnly。JS からは触れない）
      const headers = cid ? { 'set-cookie': `shop_cid=${cid}; Path=/; Max-Age=${30 * DAY}; HttpOnly; Secure; SameSite=Lax` } : {};
      return html(res, `<h1>豆のお店</h1><form method="post" action="/buy"><button id="buy">買う</button></form><script src="https://asp.test/tag.js"></script>`, headers);
    }
    if (url.pathname === '/buy' && req.method === 'POST') {
      const order = `o${++seq}`;
      // (c) 購入の処理の中で、お店のサーバーから ASP へ成果を送る（S2S のポストバック。ここでは同じ処理の中で台帳を呼ぶ）
      convert('c', order, cookies(req).shop_cid);
      res.writeHead(303, { location: `/thanks?order=${order}` });
      return res.end();
    }
    if (url.pathname === '/thanks') {
      const order = url.searchParams.get('order');
      // (a) ASP のピクセル（ASP の cookie が付けば成果）と、(b) ASP の JS
      return html(res, `<h1 data-order="${order}">ご購入ありがとうございます</h1><img src="https://asp.test/px?method=a&order=${order}"><script src="https://asp.test/tag.js"></script>`);
    }
    res.writeHead(404); res.end();
  },
};

https({ key: readFileSync('certs/key.pem'), cert: readFileSync('certs/cert.pem') }, (req, res) => {
  const host = req.headers.host.split(':')[0];
  const url = new URL(req.url, `https://${host}`);
  (sites[host] ?? ((q, r) => { r.writeHead(404); r.end(); }))(req, res, url);
}).listen(8443, '127.0.0.1');

// プロキシ: どの host:443 への CONNECT も 8443 につなぐ
const proxy = http((req, res) => { res.writeHead(400); res.end('https only'); });
proxy.on('connect', (req, socket, head) => {
  const up = connect(8443, '127.0.0.1', () => { socket.write('HTTP/1.1 200 Connection Established\r\n\r\n'); up.write(head); up.pipe(socket); socket.pipe(up); });
  up.on('error', () => socket.destroy()); socket.on('error', () => up.destroy());
});
proxy.listen(8080, '127.0.0.1');

// 台帳を読む・消す（測るスクリプト用）
http((req, res) => {
  if (req.url === '/reset') { ledger.clicks = {}; ledger.conversions = []; ledger.rejected = []; }
  res.writeHead(200, { 'content-type': 'application/json' });
  res.end(JSON.stringify(ledger));
}).listen(8081, '127.0.0.1', () => console.log(`day83 server: https 8443, proxy 8080, ledger 8081, DEDUPE=${DEDUPE}, CLICK_GUARD=${CLICK_GUARD}`));
