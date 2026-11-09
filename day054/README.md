# day54 コーポレートサイト（WordPress・Jamstack＋ヘッドレス CMS・Next.js の ISR・ヘッドレス WordPress）

架空の会社（Example Holdings）のトップ・ニュース・IR・問い合わせを、4 つの構成で作り比べる。見た目でなく、書く人・公開の時刻・アクセスの山・送信の受け手がどの構成でどう効くかを測る。使い捨ての実験なので `day054/` の中に置く。

| | 構成 | 読者に返すもの | 公開してよいかを判断する所 |
|---|---|---|---|
| A | WordPress（nginx + php-fpm + MariaDB） | 毎回 PHP が作る | WordPress（毎回） |
| B | Astro + Strapi | ビルドした静的ファイル（nginx） | ビルドの時だけ |
| C | Next.js（ISR）+ Strapi | 作り置き。無い時だけ Strapi を読む | Next.js が読む API |
| D | Next.js（ISR）+ WordPress の REST | 作り置き。無い時だけ WordPress を読む | Next.js が読む API |

## まとめ

```
A WordPress     : 1 か所で済む。公開・プレビューは標準。作り置きなしは php-fpm の 5 本で約 300 req/s、1 秒の作り置きで 2 万を超える
B Astro+Strapi  : 配るのは軽く速い。公開はビルドの約 3 秒遅れる。下書きを見る口も、問い合わせの受け手もない
C Next+Strapi   : 作り直しを 1 回にまとめて CMS を守る。知らせが届かないと古いまま。捨てた直後は古い版（STALE）を返す
D Next+WP       : 読者からは C と同じ。知らせは自分で書き、削除と CLI で抜けた。公開済みの記事の直しをプレビューできない
共通            : 添付の PDF は記事と別に配られ、公開前でも取れ、取り下げても残る。メールの From は自社のドメインにする
```

| | A | B | C | D |
|---|---|---|---|---|
| 記事の TTFB | 10〜15ms | 0.7〜1.0ms | 1.4〜2.2ms | 1.4〜2.4ms |
| 公開からトップまで | 0.2〜0.8 秒 | 3〜12 秒 | 0.3〜0.8 秒 | 0.4〜1.7 秒 |
| 知らせが要るか | 要らない | Webhook とビルドフック | Webhook | 自分で書く mu-plugin |
| 予約公開（毎分の cron） | +8.6〜58.4 秒 | +12.9〜53.2 秒 | +10.8〜51.1 秒 | A の 0.5 秒後 |
| 下書きのプレビュー | 標準 | なし | Draft Mode | Draft Mode（公開済みの直しは見えない） |
| 同時 200 本の req/s | 294〜343（作り置き 1 秒で 17,075〜23,154） | 5,844〜6,419 | 3,153〜3,965 | 3,178〜4,006 |
| そのとき CMS に届く数 | 全部（作り置きで 1 秒に 1 本） | 0 | 1 回分 | 1 回分 |
| 問い合わせの受け手 | `admin-post.php` | なし（405） | Route Handler | Route Handler |
| 配る時のメモリ | 約 165MB | 8MB | 185〜196MB | 192〜223MB |

**選び方**: 架空の会社のような、記事と問い合わせだけのサイトなら、A に nginx の 1 秒の作り置きを足すのが一番手堅い。公開・予約・プレビュー・問い合わせが 1 か所で済み、知らせの抜けと STALE がなく、速さも B に並ぶ（B の遅さは手元のファイル共有のせい）。

- 予約は WP-Cron を外から呼ぶ
- メールは `wp_mail_from` で自社のドメインから送る
- IR の PDF は、公開の時刻まで上げない

B は書く頻度が低く、静的な配信（CDN）に置きたい時。C・D は、ログインのある画面などのアプリを同じ Next.js に載せる時に選ぶ。C・D は CMS と表示の 2 つを運用し、知らせ（公開・取り下げ・削除・CLI）の抜けを全部塞ぐ必要がある。

## 進め方

1=準備（同じデータを 4 つで出す）、2=ニュース（公開までの時間・プレビュー）、3=予約公開、4=IR（公開前の漏れ）、5=発表直後の集中、6=問い合わせ、7=まとめ

```sh
# 依存はコンテナの中で入れる（sharp などがホストの macOS とずれないように）
docker run --rm -v "$PWD/next":/w -w /w node:24-alpine npm ci; docker run --rm -v "$PWD/astro":/w -w /w node:24-alpine npm install
docker run --rm -v "$PWD/strapi":/w -w /w node:24-alpine npm install   # strapi/ は create-strapi@5.61.0（--js --dbclient=postgres）で作った。.env は作り直す。ロックファイルは Dependabot のセキュリティ更新が失敗し続けたので消した
node gen.mjs && mkdir -p data/out          # data/ にニュース 100・IR 20（PDF 付き）。data/out はトークンと鍵（git の外）
docker compose up -d wpdb wp wpweb cmsdb strapi astro
docker compose run --rm wpcli wp core install --url=http://localhost:5401 --title="Example Holdings" --admin_user=admin --admin_password=admin-pass --admin_email=admin@example.com --skip-email
docker compose run --rm wpcli wp theme activate corp
docker compose run --rm wpcli wp rewrite structure '/%category%/%postname%/'
docker compose run --rm wpcli wp eval-file /seed.php          # 120 本と PDF
docker compose run --rm astro-build                            # B のビルド
docker compose up -d next-strapi; docker compose up -d next-wp # C・D（起動の時に next build。同時に作ると遅い）
sh step1.sh ttfb; sh step1.sh ab; sh step1.sh cold
# ステップ2: 知らせ（Strapi の Webhook・B のビルドフック）と WordPress のアプリケーションパスワード
docker compose run --rm wpcli wp config set WP_ENVIRONMENT_TYPE local
docker compose run --rm wpcli wp user application-password create admin day54 --porcelain > data/out/wp-app-password.txt
DAY54_WEBHOOKS=1 docker compose up -d strapi astro-hook   # strapi は data/out/strapi-tokens.json を書く
node step2.mjs publish 3 20; node step2-preview.mjs; node step2.mjs cleanup
# ステップ3: 予約公開（Strapi の cron と、WordPress を外から呼ぶ cron）
docker compose run --rm wpcli wp config set DISABLE_WP_CRON true --raw
DAY54_WEBHOOKS=1 DAY54_CRON=1 docker compose up -d strapi wpcron
node step3.mjs 90 150; node step2.mjs cleanup
# ステップ4: 公開前の IR と取り下げ
node step4.mjs before; node step4.mjs after; node step4.mjs cleanup
# ステップ5: 公開の直後に同時 200 本・10 秒
sh step5.sh top; sh step5.sh article
WPWEB_CONF=nginx-cache.conf docker compose up -d --force-recreate wpweb; sh step5.sh top A; docker compose up -d --force-recreate wpweb
node step2.mjs cleanup
# ステップ6: 問い合わせ。data/out/corp.test.zone は DKIM の鍵から作る（openssl genrsa -out data/out/dkim.pem 2048。公開鍵を d54._domainkey の TXT に入れる）
docker compose up -d mailpit dns   # 受信箱は http://localhost:5425/
docker compose run --rm wpcli wp post create --post_type=page --post_status=publish --post_name=contact --post_title=お問い合わせ
DAY54_MAIL_FROM=noreply@corp.test DAY54_SPAM_GUARD=1 docker compose up -d --force-recreate wp next-strapi next-wp
node step6.mjs 100
docker compose run --rm mailcheck sh -c "pip -q install dkimpy dnspython && python step6-mail.py"
```

Strapi は起動の時に記事を入れ、公開の役（Public）に `find`・`findOne` を許す（[strapi/src/index.js](strapi/src/index.js)）。WordPress は 4 つと同じ HTML を出す最小のテーマ `corp`（[wordpress/corp/](wordpress/corp/)）にした。C と D は同じ Next.js のコード（[next/lib/cms.js](next/lib/cms.js)）で、`SOURCE` と出力先だけが違う。

## ステップ1 準備（同じデータを 4 つで出す）

WordPress 7.1.3（php 8.4・MariaDB 11.8）・Strapi 5.61.0（PostgreSQL 17）・Astro 7.4.7・Next.js 16.4.5・Node 24。測るのは同じ Docker のネットワークの中の curl と `ab` から（ホストからはポートの中継が上限になる）。記事のページの req/s は同時 20 本で、3 回の幅。

| ニュースの記事のページ | 予想 A | A | 予想 B | B | 予想 C | C | 予想 D | D |
|---|---|---|---|---|---|---|---|---|
| TTFB（2 回目以降の中央値） | 80ms | 10〜15ms | 1ms | 0.7〜1.0ms | 3ms | 1.4〜2.2ms | 3ms | 1.4〜2.4ms |
| 冷えた後の 1 回目 | 150ms | 307〜504ms | | | 80ms | 外枠 14〜17ms・全部 55〜59ms → 次が 143〜158ms | 150ms | 同じ形 |
| req/s | 100 | 193〜279 | 1 万 | 1,798〜5,331 | 2,000 | 414〜2,135 | 2,000 | 817〜1,874 |
| 配信だけのメモリ | 450MB | 約 165MB | 10MB | 8MB | 150MB | 185〜196MB | 150MB | 192〜223MB |
| 書く時も含むメモリ | 450MB | 約 165MB | 400MB | 約 237MB | 550MB | 約 414MB | 600MB | 約 360MB |
| 120 本のビルド | | なし | 3 秒 | ページ 1.0 秒・全体 4.1〜6.9 秒 | 10 秒 | 18.5〜28.8 秒 | 10 秒 | 22.6〜58.0 秒 |
| HTML（記事、圧縮なし / gzip） | | 2.7KB / なし | | 2.7KB / なし | | 11.6KB / 3.0KB | | 11.6KB / 3.0KB |

- **A は php-fpm の 5 本で頭打ちになる**。負荷の最中の子は 5 本ちょうどで、php は CPU 347%。1 本が約 18ms で、同時 20 本では残りが待つので p50 は 61〜71ms になる。TTFB は予想の 1/8 で、作るのは速いが並べられない
- **冷えた A は OPcache（PHP のコードの作り置き）の分だけ遅い**。php-fpm の再起動の直後は 307〜504ms、2 回目は 16〜40ms
- **C・D は捨てた後に 2 回作る**。1 回目は印のない応答で、外枠を先に返し中身を流す。2 回目が `MISS` で、作り置きにするページを丸ごと作るまで待たせる。3 回目から `HIT` で 2〜9ms
- **読者から見ると C と D は同じ**。本文の文字は 4 つとも一致し、C・D は 3 回とも HTML まで同じ大きさ。差は CMS の側（書く画面・メモリ・ビルドの時の読み出し）に出る
- **Next.js の HTML は同じ内容を 2 回持つ**。表示用の HTML と、ブラウザで組み立て直すための RSC のデータを埋め込むので、A・B の 4 倍になり、JS が 6 本付く
- **ビルドが予想より 2〜6 倍遅い**。C と D を同時に作ると、ページを作る部分が 79〜81 秒、1 つずつだと 7.4〜22.9 秒になった。2 回目からは Turbopack のファイルの作り置きで速くなる。Strapi の読み出しは 1 回 33〜173ms で 33 回だけで、原因ではない
- **Strapi の管理画面のビルドに 134 秒**。起動に合計 170 秒かかり、`node_modules` は 691MB。1 本の記事は下書きと公開版の 2 行（`id` が 240 まで）になる
- req/s の幅は、同じ VM で `ab` と相手が CPU を取り合うため。B・C の 2 回目は他より 2〜5 倍遅かった

測り方の失敗が 2 つあった。どちらも、エラーにならないまま違うものを測っていた。

| 起きたこと | 原因 | 直し方 |
|---|---|---|
| A の値がすべて 301 だった | WordPress は登録した URL（`localhost:5401`）と違う Host で来ると飛ばす。`ab` は 301 を失敗に数えない | `Host` を付け、`Non-2xx` も出す。301 でも速さはほぼ同じ（WordPress の起動が大半） |
| 作り置きを捨てたつもりで HIT を測った | `trailingSlash: true` で `POST /api/revalidate` が 308 になり、curl は追わない | `/api/revalidate/` に送る。CMS の Webhook でも同じことが起きる |

## ステップ2 ニュース（公開までの時間・プレビュー）

公開の API を送ってから、トップに題が出るまで（[step2.mjs](step2.mjs)。トップを 50ms ごとに読む）。Strapi への 1 回の公開で B と C を、WordPress への 1 回の公開で A と D を測った。時間は公開の API（Strapi 49〜244ms、WordPress 114〜654ms）を含む。

| 公開からトップに出るまで | A | B | C | D |
|---|---|---|---|---|
| 予想 | 0 秒 | 5〜7 秒 | 1 秒以内 | 1 秒以内 |
| 知らせなし | 0.16〜0.55 秒 | 出ない | 出ない | 1 回目 0.85 秒、2・3 回目は出ない |
| 知らせあり | 0.19〜0.83 秒 | 3.0〜12.0 秒 | 0.32〜0.83 秒 | 0.35〜1.69 秒 |
| 知らせの仕組み | 要らない | Strapi の Webhook → ビルドフック（[astro/hook.js](astro/hook.js)） | Strapi の Webhook → `revalidateTag` | 自分で書いた mu-plugin（[wordpress/mu-plugins/](wordpress/mu-plugins/day54-revalidate.php)） |

- **B は 1 回のビルドが約 3 秒**。12 秒の回は、消した時の知らせのビルドが前に溜まっていた。Webhook は `entry.publish`・`entry.unpublish`・`entry.delete` に付け、下書きの保存ではビルドしなかった
- **知らせなしの D の 1 回目だけ出た**。2 日ぶりの最初のアクセスで D が WordPress を一度読み直していた。続けて公開した 2 回と、何もしない 30 秒では読み直さず、C では起きなかった
- **知らせが届かないと、次の公開まで古いまま**。C をネットワークから外して公開し、つなぎ直して 2 分たっても出なかった。Strapi は送り直さず、ログにも残らない。一時停止（`pause`）では、OS が接続を溜めて再開後に処理したので、届かない状態にならなかった
- **消した時に知らせない口がある**。WordPress は REST の `force=true` でゴミ箱を通らずに消すと `transition_post_status` を呼ばない。`deleted_post` を足すまで、消した 3 本が D のトップに残った。C は消した直後の数秒だけ古い版を返した

並べ方の失敗が 1 つあった。トップは「日付の新しい順に 5 本」だが、同じ日の記事が 6 本になると、Strapi では新しい記事が 5 本に入らず、知らせが届いても出なかった。同じ日付の中の順が決まっていないため。`sort[1]=publishedAt:desc` を足した。WordPress は時刻まで持つので起きない。

### プレビュー

下書きを 1 本ずつ作り、外から・プレビューで・プレビューの後に見た（[step2-preview.mjs](step2-preview.mjs)）。C・D は合言葉付きの `/api/draft/` で Draft Mode の Cookie（`__prerender_bypass`）を付け、その時だけ作り置きを通らずに CMS の資格で下書きを読む。

| 下書き | A | B | C | D |
|---|---|---|---|---|
| 外から記事のページ | 404 | 404 | 1 回目 200・2 回目 404 | 同じ |
| プレビュー | ログインの Cookie で見える | できない | 見える（合言葉違いは 403） | 見える |
| プレビューの後に外から | | | 404 | 404 |
| 公開済みを下書きで直した題 | | 公開版のまま | プレビューで見える | **見えない** |

- **Strapi の公開の API から下書きが読めた**。公開の役に `find` を許すと、トークンなしで `?status=draft` の下書きが返った（124 件、公開版は 123 件）。B・C の画面には出ないが、API から読める。コントローラーで、トークンのない呼び出しの `status` を捨てて塞いだ（[strapi/src/api/article/controllers/article.js](strapi/src/api/article/controllers/article.js)）。トークンの方式の名前を `api-token` で比べたら、プレビューのトークンでも 0 件になった。5.61 では `content-api-token`
- WordPress の REST は、資格なしの `status=draft` を 400、下書きの ID を 401 で断った
- **D は公開済みの記事の直しをプレビューできない**。WordPress は公開済みの記事を REST で直すとすぐ公開になるので、直しは自動保存（`autosaves`）に入る。D は `posts` を読むので公開版を出す。A は WordPress の画面で見る
- **C・D の無い記事の 1 回目は 200**。外枠を先に 200 で返し、中身で「見つからない」を流すため。2 回目からは 404
- **B は下書きを見る口がない**。静的ファイルは公開版だけで作るので、見るには C のような動く口が別に要る

測るまわりの失敗: php-fpm のコンテナを作り直すと、nginx が起動の時に引いた古い IP へ送り続けて 502 になった。nginx の再起動で直る。

## ステップ3 予約公開

IR を 70〜110 秒後に予約し、予定の時刻から何秒遅れてトップに出るか（[step3.mjs](step3.mjs)。トップを 0.5 秒ごとに読む）。WordPress は `status: future`、Strapi は自分で足した `publishAt` の項目に入れた。

| 予定から出るまで | A | B | C | D |
|---|---|---|---|---|
| 予想（そのまま） | 出ない | 最大 60 秒＋3 秒 | 最大 60 秒＋0.5 秒 | 出ない |
| そのまま | 150 秒で出ない（`future` のまま） | 出ない | 出ない | 出ない |
| 直した後（3 回） | +8.6・+28.6・+58.4 秒 | +12.9・+43.2・+53.2 秒 | +10.8・+41.0・+51.1 秒 | A の 0.5 秒後 |
| 予定より前に出た | 0 回 | 0 回 | 0 回 | 0 回 |

- **A は WordPress が自分を呼べずに止まった**。WP-Cron は、アクセスのたびに自分の URL の `wp-cron.php` を HTTP で呼ぶ。php のコンテナから `http://localhost:5401/wp-cron.php` は `Failed to connect`（`localhost` はコンテナ自身）で、期限切れの cron が 7 件溜まった。`DISABLE_WP_CRON` にして、外のコンテナ（`wpcron`）から 1 分ごとに呼ぶ形にした。予約は WordPress の画面では「予約投稿に失敗」と出る
- **溜まった鍵で 1 回空振りした**。届かない自分呼びが `doing_cron` の鍵（60 秒）だけを残し、直後の外からの呼び出しは何もせずに 200 を返した。次の回で公開した
- **Strapi 5 の予約（Releases）は有料のライセンスだけ**。無料版の一覧は空で、使えない。毎分の cron（[strapi/config/cron-tasks.js](strapi/config/cron-tasks.js)）で「`publishAt` を過ぎた下書き」を公開し、ステップ2 の Webhook で B・C に知らせた。初めは `env.bool('DAY54_CRON')` にしたため、`1` が偽になって cron が動かなかった（`env.bool` は `'true'` だけを真にする）
- **遅れは cron の時計で決まる**。Strapi の cron は毎分 0 秒で、遅れは 40.1・10.1・50.1 秒。B はそこからビルドの約 3 秒、C は約 1 秒。WordPress の外の cron は毎分 17 秒で、遅れは 57・27・7 秒。A は約 1.5 秒、D はその 0.5 秒後。時刻の厳守が要る IR は、cron の間隔を縮めるか、時刻ちょうどに動く仕組みにする
- **C は作り置きを捨てた後、しばらく古い版を返す**。`revalidateTag(tag, { expire: 0 })` でも、最初のアクセスで裏の作り直しが始まり、終わるまでに来た 3 本は `STALE` だった。公開の後に誰も来なければ、古い版のまま残る

## ステップ4 IR（公開前の漏れ・取り下げの後）

1 時間後に予約した IR に、推測しやすい名前の PDF（`2026-q2-kessan.pdf`）を付け、外から取れる道を試した（[step4.mjs](step4.mjs)）。その後に公開して一覧に出し、取り下げた直後を見た。

| 公開の前 | 予想 | 結果 |
|---|---|---|
| A 記事・`?p=ID`・添付のページ | 404 | 404 |
| A の PDF（`uploads/2026/11/2026-q2-kessan.pdf` を推測） | 200 | **200** |
| A の REST（`/media/ID`・`/media` の一覧）・検索・RSS・サイトマップ | | 401・出ない・出ない・出ない・出ない |
| A の `uploads/2026/11/` の一覧 | | 403 |
| C・D の記事 | 404 | 404 |
| Strapi の PDF（URL を知っている） | 200 | 200 |
| Strapi の PDF（ハッシュを外して推測） | 推測できない | 404。名前は `2026_q2_kessan_f3ca8e6240.pdf`（16 進 10 桁） |
| Strapi の `/api/upload/files`・`?status=draft`（公開の役） | | 403・0 件（ステップ2 で塞いだ） |

- **WordPress の添付は記事の公開と関係なく置かれる**。nginx が PHP を通さずにファイルを返すので、記事が予約中でも PDF は取れる。フォルダは記事の日付でなく、上げた年月。D の PDF も同じ WordPress の URL を指す
- **取り下げても PDF は消えない**。取り下げの後も、A・Strapi とも PDF は 200 のまま。添付ごと消して初めて 404 になった

| 取り下げてから | A | B | C | D |
|---|---|---|---|---|
| 予想 | 404 | ビルドの約 3 秒は見える | 1 回目は見える | 1 回目は見える |
| 直後 | 404 | 見える | 見える | 見える |
| 1 秒後 | 404 | 見える | 404 | 404 |
| 5 秒後 | 404 | 404 | 404 | 404 |

- C・D は、取り下げの後の最初のアクセスに古い版（`STALE`）を返し、裏で作り直す（ステップ3 と同じ）
- **wp-cli で状態を変えると D に知らせなかった**。wp-cli のコンテナに mu-plugin を置いておらず、知らせのフックが読み込まれなかった。Web のサーバーにだけ入れたプラグインは、cron や CLI の側では動かない
- Strapi 5 の REST には取り下げの口がない（`/actions/unpublish` は 405）。トークンでだけ呼べる口を足した（[strapi/src/api/article/routes/unpublish.js](strapi/src/api/article/routes/unpublish.js)。トークンなしは 403）
- 測るまわりの失敗: wp-cli で `post_date` だけを今にすると、`post_date_gmt` が未来のまま残り、WordPress が予約に戻した。題の時刻の数字で探したら、404 のページのデータに入る slug に当たった

## ステップ5 発表直後の集中

公開して C・D の作り置きを捨てさせ、誰も来ないうちに、4 つを順に同時 200 本で 10 秒ずつ叩いた（[step5.sh](step5.sh)）。叩いている間に CMS へ届いた数を、ログの時刻で区切って数えた。B のビルドが終わるまで 15 秒待った（6 秒では A を叩く間に B のビルドが走り、A が 51 req/s に落ちた）。

| 同時 200 本・10 秒 | 予想 A | A | A＋作り置き 1 秒 | B | C | D |
|---|---|---|---|---|---|---|
| トップの req/s | 270 | 294 | 17,075〜22,711 | 5,844 | 3,404〜3,965 | 4,006 |
| トップの p99 | 1 秒超 | 860ms | 17〜52ms | 97ms | 97〜169ms | 112ms |
| 新しい記事の req/s | | 343 | 22,823〜23,154 | 6,419 | 3,153〜3,441 | 3,178 |
| 失敗・2xx 以外 | 0 | 0 | 0 | 0 | 0 | 0 |
| CMS に届いた数（トップ） | 全部 | 全部（約 3,000） | PHP に 6 本 | 0 | Strapi 3 | wp-json 6 |
| CMS に届いた数（新しい記事） | 全部 | 全部 | | 0 | Strapi 2 | wp-json 4 |
| 古い版を受け取った数 | | 0 | | 0 | トップ 115〜116 | トップ 186〜245 |

予想は A＋作り置き 4,000・B 5,000・C と D 1,500 req/s、CMS に届くのは C・D で 1〜2 本、新しい記事は数本。

- **C・D は CMS への読み出しを 1 回の作り直しにまとめる**。トップは Strapi 3 本（ニュースの 2 ページと IR）、WordPress 6 本（カテゴリー 2・一覧 4）で、どちらも 1 回分。ビルドの時になかった新しい記事のページも、同時 200 本で 1 回分（Strapi 2・wp-json 4）だった。古い版を受け取ったのはトップで 115〜245 本（叩き始めの約 0.05 秒分）。新しい記事は最初の 1 本だけが外枠を流す形で、残りは作り置き
- **A は php-fpm の 5 本のまま**。同時 200 本でも 294〜343 req/s で、残りは待つので p50 は 566〜647ms。止まりはしなかった
- **1 秒の作り置きで A が一番速くなった**。nginx の `fastcgi_cache` を 1 秒、`fastcgi_cache_lock`（同時に来た人には 1 本だけ作らせる）と `use_stale updating`（作り直しの間は古い版）で、22.7 万本の応答のうち PHP に届いたのは 6 本。ログインの Cookie を持つ人は `BYPASS`（[wordpress/nginx-cache.conf](wordpress/nginx-cache.conf)。`WPWEB_CONF=nginx-cache.conf` で使う）。公開の反映は最大 1 秒遅れる
- **B が A＋作り置きより遅いのは、手元のファイル共有のせい**。B の nginx は Mac のフォルダを bind mount で読んでいる。同じファイルをコンテナの中に写すと 22,523 req/s で、A＋作り置きと同じになった。本番のサーバーや CDN では起きない差
- `ab` は 1 本目と長さの違う応答を失敗に数える。1 本目が古い版だと、作り直した後の新しい版が全部失敗に入るので、「全数 − 失敗（Length）」を古い版の数にした

## ステップ6 問い合わせ

| | 受け手 | 送る |
|---|---|---|
| A | `admin-post.php`（[wordpress/mu-plugins/day54-contact.php](wordpress/mu-plugins/day54-contact.php)） | `wp_mail` → Mailpit |
| B | なし（自分への POST は nginx が 405）。C の受け口に送り、時刻と署名は開いた時に C から取る | |
| C・D | Route Handler（[next/app/api/contact/route.js](next/app/api/contact/route.js)） | nodemailer → Mailpit |

どれも会社あてと自動返信の 2 通を送り、問い合わせは保存しない。迷惑な送信の対策は `DAY54_SPAM_GUARD=1` の時だけ有効で、次の 3 つ。

- ハニーポット: 人には見えない欄 `website`
- 署名付きの時刻: 開いてから 3 秒〜1 時間だけ受け付ける
- 回数の制限: IP ごとに 10 分で 5 回

送った後に、ログ（6 つのコンテナ）に問い合わせのメールアドレスは 0 行だった。

**既定の WordPress はメールを送れない**。`wp_mail` は `false` を返し、理由は `Invalid address: (From): wordpress@localhost` だった。PHPMailer が `localhost` を不正なドメインとして断るため。コンテナには `sendmail` もない。フォームには「送れませんでした」と出るが、受け手が `wp_mail` の戻り値を見ないと「送信しました」のまま消える。`phpmailer_init` の中で送り主を変えても直らなかった。`wp_mail` はその前に既定の送り主を設定して失敗するので、`wp_mail_from` のフィルターで変える。

### ボット

ボットに 100 回ずつ送らせた（[step6.mjs](step6.mjs)）。

- **素朴**: 全部の欄を埋めて直接 POST する
- **読む**: フォームの隠れた欄を写し、全部の欄を埋めてすぐ送る
- **慎重**: ハニーポットを空にし、3.5 秒待つ。B では C から時刻を取る

| 通った数 | 予想 | A | B | C | D |
|---|---|---|---|---|---|
| 対策なし（3 種とも） | 100 | 100 | 100 | 100 | 100 |
| 対策あり・素朴 | 0 | 0（ハニーポット） | 0 | 0 | 0 |
| 対策あり・読む | 0 | 0（ハニーポット） | 0 | 0 | 0 |
| 対策あり・慎重 | すり抜ける | 5（残りは回数の制限） | 5 | 0 | 5 |

- 全部の欄を埋めるボットは、ハニーポットで全部止まった。人と同じに振る舞うボットには、回数の制限だけが効く
- **C の慎重が 0 だったのは、B と受け口を共有したため**。B の試験で同じ IP の 5 回を使い切っていた。Next.js の回数は 1 台のメモリの中なので、台を増やすと台の数だけ通る（day34）
- Mailpit は既定で 500 通までしか残さない。対策なしの 1,200 回（2,400 通）は 500 通で頭打ちだったので、受け付けた数（戻り先の `?sent=1`）で数えた

### メールの送り主の判定

手元の DNS（CoreDNS）に、2 つのドメインの記録を置いた。

- `corp.test`: SPF（`ip4:172.16.0.0/12 -all`）、DKIM の公開鍵（セレクタ `d54`）、DMARC（`p=reject`）
- `gmail.test`: SPF（`-all`）、DMARC（`p=reject`）

Mailpit に届いたメールを、受け取る側と同じ手順で判定した（[step6-mail.py](step6-mail.py)。dkimpy と dnspython を使う）。

| From | 封筒の送り主（Return-Path） | SPF | DKIM | DMARC |
|---|---|---|---|---|
| `wordpress@localhost`（既定） | | 送れない | | |
| `noreply@corp.test`・署名なし | `noreply@corp.test` | pass | none | pass（SPF で揃う） |
| `noreply@corp.test`・DKIM | `noreply@corp.test` | pass | pass | pass |
| `taro@gmail.test`（問い合わせた人）・DKIM | `noreply@corp.test` | pass | pass（`d=corp.test`） | **fail → reject** |
| `taro@gmail.test`・署名なし | `noreply@corp.test` | pass | none | **fail → reject** |
| C（nodemailer）・DKIM | `noreply@corp.test` | pass | pass | pass |

- **SPF と DKIM が通っても、DMARC は From のドメインで決まる**。問い合わせた人を From にすると、会社のドメインで通った SPF・DKIM が From と揃わず、`gmail.test` の `reject` で届かない。問い合わせた人のアドレスは `Reply-To` に入れる
- **DKIM の `i=` は `d=` の中でないと署名が無効になる**。From を `gmail.test` にした時に `i=` も合わせたら、DKIM が fail になった
- 判定のスクリプトで、接続元の IP を読み違えた。nodemailer は HELO（挨拶）で `[127.0.0.1]` と名乗るので、`Received` の最初の `[ ]` を読むと SPF が fail に見えた。括弧の中の接続元を読むように直した

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 4 つで同じ中身を出せるか | 本文の文字は 4 つとも一致（C・D はページごとの `<title>` だけない） |
| 見る時の速さと重さ | B が最速・最軽量。A は php-fpm の 5 本で 193〜279 req/s。C・D は同じ |
| 書いてから公開までの時間 | A 0.2〜0.8 秒、C・D 0.3〜1.7 秒、B 3〜12 秒。B・C・D は知らせが要り、届かないと次の公開まで古い |
| 予約公開 | そのままでは 4 つとも出ない。直すと cron の間隔（1 分）の分だけ遅れ、早くは出ない |
| IR が公開前に漏れないか | 記事はどれも漏れない。WordPress の PDF は推測した URL で公開前に取れ、取り下げても残る。C・D は取り下げの直後の 1 回、B は約 3 秒見える |
| 発表直後のアクセスの集中 | どれも落ちない。C・D は CMS へ 1 回分しか読まない。A は作り置きなしだと 294〜343 req/s・p50 約 0.6 秒、1 秒の作り置きで 2 万 req/s を超え、PHP に届くのは 1 秒に 1 本 |
| 問い合わせ | B は受け手がなく 405。ハニーポットで素朴なボットは 0 本、人と同じボットは回数の制限で 5 本。既定の WordPress は送り主が不正でメールを送れず、From を問い合わせた人にすると DMARC で届かない |
| 下書きのプレビュー | A は標準、C・D は Draft Mode。D は公開済みの記事の直しを見られない。Strapi は公開の API から下書きが漏れた |

## 後片付け

`docker compose down -v` で、コンテナとボリュームを消した。この day で取ったイメージ（mariadb・wordpress:cli・mailpit・coredns・python・httpd・curl）も消した。手元の `node_modules`・ビルドの出力・`data/`（トークン・DKIM の秘密鍵・アプリケーションパスワード）は消し、記録として残すのはコードと設定だけにした。
