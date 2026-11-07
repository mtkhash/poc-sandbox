# day54 コーポレートサイト（WordPress・Jamstack＋ヘッドレス CMS・Next.js の ISR・ヘッドレス WordPress）

架空の会社（Example Holdings）のトップ・ニュース・IR・問い合わせを、4 つの構成で作り比べる。見た目でなく、書く人・公開の時刻・アクセスの山・送信の受け手がどの構成でどう効くかを測る。使い捨ての実験なので `day054/` の中に置く。

| | 構成 | 読者に返すもの | 公開してよいかを判断する所 |
|---|---|---|---|
| A | WordPress（nginx + php-fpm + MariaDB） | 毎回 PHP が作る | WordPress（毎回） |
| B | Astro + Strapi | ビルドした静的ファイル（nginx） | ビルドの時だけ |
| C | Next.js（ISR）+ Strapi | 作り置き。無い時だけ Strapi を読む | Next.js が読む API |
| D | Next.js（ISR）+ WordPress の REST | 作り置き。無い時だけ WordPress を読む | Next.js が読む API |

## 進め方

1=準備（同じデータを 4 つで出す）、2=ニュース（公開までの時間・プレビュー）、3=予約公開、4=IR（公開前の漏れ）、5=発表直後の集中、6=問い合わせ、7=まとめ

```sh
node gen.mjs                               # data/ にニュース 100・IR 20（PDF 付き）
docker compose up -d wpdb wp wpweb cmsdb strapi astro
docker compose run --rm wpcli wp core install --url=http://localhost:5401 --title="Example Holdings" --admin_user=admin --admin_password=admin-pass --admin_email=admin@example.com --skip-email
docker compose run --rm wpcli wp theme activate corp
docker compose run --rm wpcli wp rewrite structure '/%category%/%postname%/'
docker compose run --rm wpcli wp eval-file /seed.php          # 120 本と PDF
docker compose run --rm astro-build                            # B のビルド
docker compose up -d next-strapi; docker compose up -d next-wp # C・D（起動の時に next build。同時に作ると遅い）
sh step1.sh ttfb; sh step1.sh ab; sh step1.sh cold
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

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 4 つで同じ中身を出せるか | 本文の文字は 4 つとも一致（C・D はページごとの `<title>` だけない） |
| 見る時の速さと重さ | B が最速・最軽量。A は php-fpm の 5 本で 193〜279 req/s。C・D は同じ |
