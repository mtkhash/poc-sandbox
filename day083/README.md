# day83 アフィリエイト

メディア（`media.test`）・ASP（`asp.test`）・広告主（`shop.test`）の 3 役を手元に別々のサイトとして立て、「広告を押す → 買う → ASP の台帳でメディアにつながる」が、成果の知らせ方とブラウザによってどこで切れるかを測る。

ステップ: 1=3 役と 3 方式・すぐ買った時、2=cookie の期限、3=対策、4=不正と取り合い、5=表示の決まり、6=まとめ

3 つのサイトは 1 本の HTTPS のサーバー（[tools/server.mjs](tools/server.mjs)、自己署名の証明書、Host ヘッダーで分ける）で配る。Playwright の各ブラウザは手元のプロキシ（どの `CONNECT host:443` も同じサーバーへつなぐ）を通す。別のポートの `localhost` では同じサイトになり、サードパーティ cookie の扱いを比べられないため。

```sh
cd day083 && npm install && npx playwright install chromium webkit firefox
openssl req -x509 -newkey rsa:2048 -nodes -keyout certs/key.pem -out certs/cert.pem -days 30 -subj /CN=day83-local \
  -addext "subjectAltName=DNS:media.test,DNS:media2.test,DNS:asp.test,DNS:shop.test"
node tools/server.mjs &   # https 8443・プロキシ 8080・台帳 http://127.0.0.1:8081/ledger
node tools/step1.mjs && node tools/step2.mjs && node tools/step3.mjs && node tools/step4.mjs   # ステップ4 の対策の後は DEDUPE=1 CLICK_GUARD=1 node tools/server.mjs
node tools/step5.mjs && CHROME_PATH=… ./tools/step5-lh.sh && node tools/check-disclosure.mjs "https://media.test/posts/beans/?v=1"
```

| 方式 | click_id を残す所 | 成果の知らせ方 |
|---|---|---|
| (a) | ASP の 302 で `asp.test` の cookie（`SameSite=None; Secure`） | 購入完了の `<img src="https://asp.test/px">` に cookie が付く |
| (b) | LP の ASP の JS が `document.cookie` で `shop.test` の cookie | 購入完了の JS が読んで `px?cid=` に付ける |
| (c) | LP を返すお店のサーバーが `Set-Cookie`（`HttpOnly`） | 購入の処理の中でお店のサーバーから ASP へ（S2S） |

## ステータス

完了

## ステップ1: すぐ買った時

広告を押して、LP からすぐ買った（[tools/step1.mjs](tools/step1.mjs)）。

| ブラウザ | (a) | (b) | (c) |
|---|---|---|---|
| Chromium 160 | 付いた | 付いた | 付いた |
| WebKit 27.2 | なし（cookie を送らない） | 付いた | 付いた |
| Firefox 162（Playwright の既定） | 付いた | 付いた | 付いた |
| Firefox 162（`cookieBehavior=5`） | なし（cookie を送らない） | 付いた | 付いた |

- (a) は、302 の時に `asp.test` を開いて書いた cookie を、`shop.test` の中の画像の取得に付けるかで決まる。WebKit はサードパーティ cookie を送らない。Firefox の本来の既定（Total Cookie Protection、`network.cookie.cookieBehavior=5`）は、`shop.test` の中の `asp.test` を別の入れ物にするので送らない
- Playwright の Firefox は、既定で cookie をサイトごとに分けず、(a) が付いた。リダイレクトの流れでも、`asp.test` を直接開いた後でも同じで、`cookieBehavior=5` で両方とも付かなくなった。以降の Firefox は `cookieBehavior=5` で測る
- (b)(c) は click_id を `shop.test` 自身の cookie に置くので、すぐ買えばどのブラウザでも付く

## ステップ2: cookie の期限

押してすぐ買った後、ブラウザが保存した cookie の期限を `context.cookies()` で読んだ（[tools/step2.mjs](tools/step2.mjs)）。どれも `Max-Age` 30 日で書いている。

| ブラウザ | (a) `asp.test`・サーバー | (b) `shop.test`・JS | (c) `shop.test`・サーバー |
|---|---|---|---|
| Chromium | 30.00 日 | 30.00 日 | 30.00 日 |
| WebKit | 30.00 日 | 30.00 日 | 30.00 日 |
| Firefox（`cookieBehavior=5`） | 30.00 日 | 30.00 日 | 30.00 日 |

- 使い捨ての `newContext` と、ディスクに残す `launchPersistentContext` で同じだった
- Playwright の WebKit は、サードパーティ cookie は送らない（ステップ1）が、Safari の ITP の「JS で書いた cookie は 7 日まで」「追跡者から URL の ID で来たら 24 時間」は付けなかった。WebKit の `cookieStore.get()` は期限を返さず、ページの中からは照合できない。Playwright の WebKit の操作の一覧（`protocol.json`）には `ITPDebugModeEnabled` の名前があるが、ITP の上限を有効にする口はない
- ITP の期限の上限は、手元の Playwright では再現できない。測るには本物の Safari（safaridriver）と、システムの hosts・プロキシの変更が要る

## ステップ3: 広告ブロッカーと S2S

ブロッカーを真似て、`asp.test` への部品の取得（JS・画像）を `context.route` で `blockedbyclient` にした。上の画面の移動（`/click` の 302）は通した（[tools/step3.mjs](tools/step3.mjs)）。

| ブラウザ | (a) | (b) | (c) | 止めた取得 |
|---|---|---|---|---|
| Chromium | なし | なし | 付いた | `/tag.js`・`/px` |
| WebKit | なし | なし | 付いた | 同上 |
| Firefox（`cookieBehavior=5`） | なし | なし | 付いた | 同上 |

- (b) は `tag.js` が届かないので、LP で click_id を cookie に書く所から動かない。(a) は購入完了の画像が届かない。Chromium でサードパーティ cookie が使えても、ブラウザから ASP へ送る道が止まれば付かない
- (c) は、click_id が上の画面の移動（302 で LP の URL）で届き、お店のサーバーが cookie に書いて、サーバーから ASP へ送るので、ブラウザから `asp.test` への取得がなくても付く
- 上の画面の移動まで止める強い設定では、広告を押しても `chrome-error://` の画面になり、ASP のクリックの台帳も 0 件。どの方式でも付かない

## ステップ4: 不正と取り合い

[tools/step4.mjs](tools/step4.mjs) で 2 つを見た。

1. 押して買い、購入完了のページを 1 回再読み込みした
2. クッキースタッフィング: M1 の広告を押して LP で離れる → 不正なメディア `media2.test`（`<img src="https://asp.test/click?m=M2" width="0">`）を読む → `shop.test` を直接開いて買う。正しくは M1

対策の前（ASP は重複を取り除かず、`/click` は何でもクリックとして数える）:

| ブラウザ | 再読み込み後の件数 (a)・(b)・(c) | 成果の付き先 (a)・(b)・(c) | M2 のクリックの台帳 |
|---|---|---|---|
| Chromium | 2・2・1 | **M2**・M1・M1 | +1 |
| WebKit | 2・2・1 | なし・M1・M1 | +1 |
| Firefox（`cookieBehavior=5`） | 2・2・1 | なし・M1・M1 | +1 |

- 再読み込みで、購入完了のページの画像（(a)(b)）は同じ注文でもう一度届く。(c) は購入の POST の中で 1 回だけ送るので増えない
- 横取りは Chromium の (a) だけ。画像の取得の 302 で `asp_click`（`SameSite=None`）が M2 の click_id に上書きされた。(c) の `shop_cid`（`SameSite=Lax`）は別のサイトの中からの取得では書かれず、(b) は LP の JS が動かないので書かれない
- 成果を横取りできないブラウザでも、見えない画像の取得のたびに ASP のクリックの台帳は M2 で増える

対策（[tools/server.mjs](tools/server.mjs) の `DEDUPE=1`・`CLICK_GUARD=1`）:

| 対策 | 中身 | 後の結果 |
|---|---|---|
| 重複を取り除く | ASP が同じ方式・同じ注文の 2 回目を捨てる | 3 つのブラウザとも、どの方式も 1 件 |
| クリックを確かめる | `/click` で `Sec-Fetch-Dest` が `document`（上の画面の移動）でなければ 204 で返し、数えず cookie も書かない | 見えない画像の取得は 3 つのブラウザとも `image` で、M2 のクリックは 0 件、成果はすべて M1。普通に押したクリック（ステップ1）はそのまま付く |

## ステップ5: 表示の決まりと Referer

media.test に 3 つの版を置いた。(1) 表示も `rel` もなし、(2)「PR　この記事はアフィリエイト広告を利用しています」の表示＋`rel="sponsored"`、(3) (2) に `noreferrer` を足す。

| 決まり | 何のためか | 誰に向けたものか |
|---|---|---|
| ステマ規制（景品表示法の告示、2023 年 10 月 1 日から） | 事業者の表示なのに一般の消費者が判別しにくい表示を禁止 | 対象は広告主。広告主が ASP の規約・契約でメディアに表示を求める |
| `rel="sponsored"` | 報酬のあるリンクだと Google に知らせる | 検索の決まり。人の目には見えず、法律の表示の代わりにならない |

ASP の `/click` に届いた Referer（[tools/step5.mjs](tools/step5.mjs)。3 つのブラウザとも同じ）:

| (1) `rel` なし | (2) `sponsored` | (3) `sponsored noreferrer` |
|---|---|---|
| `https://media.test/` | `https://media.test/` | なし |

- 既定の `Referrer-Policy`（`strict-origin-when-cross-origin`）で、別のサイトへは記事のパス（`/posts/beans/?v=1`）を落として origin だけを送る。`sponsored` は Referer を変えない。`noreferrer` では、ASP が「登録したサイトから押されたか」を確かめられなくなる

Lighthouse 13.8 の SEO（[tools/step5-lh.sh](tools/step5-lh.sh)）は (1)(2) とも 91 点だった。採点に使う検査は 8 つ（`is-crawlable`・`document-title`・`meta-description`・`http-status-code`・`link-text`・`crawlable-anchors`・`robots-txt`・`hreflang`）で、`rel="sponsored"` や広告の表示を見るものはない。落ちたのは、どのパスにも記事を返す `/robots.txt` の 1 つ。

Lighthouse が見ない所は、[tools/check-disclosure.mjs](tools/check-disclosure.mjs)（ASP のドメインへのリンクに `sponsored` があるか、そのリンクより前に「PR」「広告」の表示があるか）で検査した。(1) は NG で終了コード 1、(2) は OK。

## ステップ6: まとめ

対策を入れた状態（`DEDUPE=1 CLICK_GUARD=1`）でステップ1〜5 を流し直し、同じ値だった。

| 方式 | 付いた所 | 切れた所 | 払うもの |
|---|---|---|---|
| (a) ASP のサードパーティ cookie | Chromium | WebKit・Firefox（`cookieBehavior=5`）、ブロッカー。再読み込みで二重。Chromium では見えない画像で横取りされる | お店はタグを貼るだけだが、付くのは Chromium だけ |
| (b) お店の JS の cookie | 3 つのブラウザ | ブロッカー（JS が届かない）。再読み込みで二重。Safari の ITP の期限の上限は手元で再現できない | タグの JS で済む。期限・ブロッカーに弱い |
| (c) サーバーの cookie＋S2S | 3 つのブラウザ、ブロッカーがあっても | ブロッカーが上の画面の移動まで止めた時だけ | お店のサーバーの改修。二重にも横取りにもならなかった |

- ASP の側で、注文の番号で重複を捨てることと、`Sec-Fetch-Dest: document` 以外のクリックを数えないことで、再読み込みの二重とクッキースタッフィングを止められた
- Playwright のブラウザは追跡防止の設定が本物と違う。Firefox は cookie をサイトごとに分けず（`cookieBehavior=5` で直る）、WebKit は ITP の期限の上限を付けない
- 広告の表示（ステマ規制）と `rel="sponsored"` は Lighthouse では検査されない。リンクと表示を見る検査を別に書く

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| ASP のサードパーティ cookie ですぐ買った時に付くブラウザ | Chromium だけ（Firefox は `cookieBehavior=5` の時） |
| お店の JS の cookie ですぐ買った時に付くブラウザ | 3 つとも |
| WebKit で JS・サーバーで書いた 30 日の cookie の期限 | どちらも 30.00 日。Playwright の WebKit は ITP の上限を付けない |
| ブロッカーが ASP の JS・画像を止めた時に付く方式 | (c) だけ |
| 購入完了の再読み込みでの件数 | (a)(b) 2 件、(c) 1 件。重複を捨てて 1 件 |
| クッキースタッフィングで横取りされる方式 | Chromium の (a) だけ。クリックの台帳の水増しは 3 つのブラウザとも。`Sec-Fetch-Dest` で 0 |
| ASP に届く Referer | `rel` なし・`sponsored` は origin だけ、`noreferrer` でなし |
| Lighthouse の SEO は広告の表示・`sponsored` で変わるか | 変わらない（91 点） |

## 後片付け

`tools/server.mjs` を止めた。`certs/`（自己署名の鍵）・`lh/`・`node_modules/` はコミットしない。
