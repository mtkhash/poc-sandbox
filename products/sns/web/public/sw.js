// Service Worker（day87 ステップ1）。ページとは別にブラウザの中で動き、このオリジンへの GET を横取りする。
//   - ページを開く要求（navigate）: まずネット。取れたら写しを置き、取れなければ写し → それもなければ /offline.html
//   - /_next/static/（名前にハッシュが入り、中身が変わらない JS・CSS）: 写しを先に。なければネットから取って置く
//   - ほか（RSC の ?_rsc=・/api/・画像など）: 横取りしない（ブラウザがそのまま取りに行く）
// 版を上げると、install で新しい写しの箱を作り、activate で古い箱を消す
const VERSION = "v2";
const PAGES = `pages-${VERSION}`;
const STATIC = `static-${VERSION}`;

// ページの写しを、圏外の頁だけ残して消す。ログアウトのボタンからも呼ばれる（postMessage）
async function clearPages() {
  const c = await caches.open(PAGES);
  for (const k of await c.keys()) if (new URL(k.url).pathname !== "/offline.html") await c.delete(k);
}

self.addEventListener("message", (e) => {
  if (e.data?.type === "logout") e.waitUntil(clearPages());
});

self.addEventListener("install", (e) => {
  // 圏外の時に返す頁を、先に置いておく
  e.waitUntil(caches.open(PAGES).then((c) => c.add("/offline.html")).then(() => self.skipWaiting()));
});

self.addEventListener("activate", (e) => {
  e.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== PAGES && k !== STATIC).map((k) => caches.delete(k))))
      // 今開いているタブも、次の要求からこの SW が受ける（既定では、次にページを開いた時から）
      .then(() => self.clients.claim()),
  );
});

self.addEventListener("fetch", (e) => {
  const req = e.request;
  const url = new URL(req.url);
  if (req.method !== "GET" || url.origin !== self.location.origin) return;

  if (req.mode === "navigate") {
    e.respondWith(
      fetch(req)
        .then((res) => {
          // 200 の時だけ写す。ログインへの 307 は、navigate では中身の見えない opaqueredirect（status 0）で届くので写さない
          if (res.ok) {
            const copy = res.clone();
            caches.open(PAGES).then((c) => c.put(req, copy));
          }
          // ログインへ送られた＝もうログインしていない（期限切れ・別の端末でログアウト）。前の人の写しを消す。
          // 消さないと、ログアウトの後に圏外で開いた時、前の人のタイムラインが出た（ステップ1の 6）
          if (res.type === "opaqueredirect") e.waitUntil(clearPages());
          return res;
        })
        .catch(async () => (await caches.match(req)) ?? (await caches.match("/offline.html"))),
    );
    return;
  }

  if (url.pathname.startsWith("/_next/static/")) {
    e.respondWith(
      caches.match(req).then((hit) =>
        hit ??
        fetch(req).then((res) => {
          if (res.ok) {
            const copy = res.clone();
            caches.open(STATIC).then((c) => c.put(req, copy));
          }
          return res;
        }),
      ),
    );
  }
});
