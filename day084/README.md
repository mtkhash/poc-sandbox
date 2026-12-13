# day84 はてなブログと WordPress の運用

リポジトリの Markdown を、はてなブログ（AtomPub）と手元の WordPress（REST API）に下書きとして送り、WordPress を自分で動かす時の運用（更新・総当たり・バックアップ・キャッシュ）を day6・day17 と比べる。

ステップ: 1=はてなブログに AtomPub、2=WordPress に REST、3=更新、4=総当たり、5=バックアップと復元、6=キャッシュ、7=まとめ

## ステータス

完了

```sh
# はてな ID・ブログ ID・API キー（設定 → 詳細設定 → AtomPub）は、リポジトリの外のファイルに置く
set -a; . ~/.config/day84/hatena.env; set +a   # HATENA_ID・HATENA_BLOG_ID・HATENA_API_KEY
node tools/hatena.mjs post posts/hello-atompub.md   # 素直に POST
node tools/hatena.mjs sync posts/sync-test.md       # 前付けの hatena_id があれば PUT、なければ POST して書き戻す
node tools/hatena.mjs list

# WordPress（nginx → wordpress:php8.4-fpm → mysql:9.7、http://localhost:8084）
cd wp && WP_ENV=local docker compose up -d
WP_ENV=local docker compose run --rm cli wp core install --url=http://localhost:8084 --title=day84 --admin_user=admin --admin_password=… --admin_email=admin@example.test --skip-email
WP_ENV=local docker compose run --rm cli wp user application-password create admin day84 --porcelain
cd .. && WP_USER=admin WP_APP_PASSWORD=… node tools/wp.mjs sync posts/wp-html.md --html   # --html なしは Markdown のまま送る
WP_ADMIN_PASSWORD=… node tools/step2-view.mjs <記事の ID> out.png                     # プレビューで <b> の中に入った文字を拾う
```

## ステップ1: はてなブログに AtomPub

[tools/hatena.mjs](tools/hatena.mjs) で、前付け（題・カテゴリ）付きの Markdown を `<content type="text/x-markdown">`・`<app:draft>yes</app:draft>` の Atom の entry にして、`https://blog.hatena.ne.jp/{ID}/{ブログID}/atom/entry` へ Basic 認証（ID と API キー）で送った。ブログの編集モードは Markdown。

| 送り方 | 応答 | 下書きの件数 |
|---|---|---|
| 同じファイルを `post` で 2 回 | 201・201（ID が別） | 2 件（題も本文も同じ） |
| `sync` を 3 回（2・3 回目は本文を直して） | POST 201 → PUT 200 → PUT 200 | 1 件 |

- 記事の ID は、はてなが POST の応答の `Location` で振る。はてなは題や本文が同じでも別の記事として作る。POST は冪等でなく、手元が ID を覚えない限り、2 回目の送信を同じ記事だと判断できない
- 公開時の URL は作った日時で決まり、同じ秒に作った 2 件目は `…/141545_1` と後ろに番号が付いた
- `sync` は、最初の POST で返った ID を前付けの `hatena_id` に書き戻し、次から `PUT /atom/entry/{ID}` で直す。day81 の Idempotency-Key と違い、送る前に ID を作れない（サーバーが振る）ので、POST が届いて応答が失われると、送り直しで 2 件になりうる
- 保存されるのは Markdown のまま（`<content type="text/x-markdown">`）。はてなが変換した HTML が `<hatena:formatted-content>` で返り、コードブロックは `lang-go` と色付け、`` `<b>` `` と `&` は文字として表示された。Atom の XML に入れる時に `&`・`<`・`>` をエスケープするのは送る側の仕事
- 1 回の POST・PUT は 250〜370 ms

## ステップ2: WordPress に REST

[wp/compose.yaml](wp/compose.yaml) で WordPress 7.2 を立て、[tools/wp.mjs](tools/wp.mjs) で `POST /wp-json/wp/v2/posts`（`status: draft`）にアプリパスワードの Basic 認証で送った。前付けの読み書きは、はてなと共通（[tools/post.mjs](tools/post.mjs)）。

**アプリパスワードは HTTPS か local の時だけ使える**

| 環境の種類（`WP_ENVIRONMENT_TYPE`） | `wp_is_application_passwords_available()` | プロフィールの画面 | wp-cli で作る | 作った値で REST の POST |
|---|---|---|---|---|
| 付けない（`production`） | false | 「HTTPS が要る。手元なら local に」とだけ出て、作るボタンなし | 作れた（24 文字） | 401 `rest_cannot_create`（未ログインの扱い） |
| `local` | true | 作るボタンあり | 作れた | 201 |

- Basic 認証は値を base64 にしただけで、HTTP では途中で読める。WordPress は HTTPS でないサイトでは、作った値があっても認証に使わない。wp-cli は機能が閉じていても値を DB に作れるが、使えない
- 公式の `wordpress` イメージは `WORDPRESS_CONFIG_EXTRA` を毎回 `eval` して `wp-config.php` に効かせる。wp-cli のコンテナにも同じ値を渡さないと、cli だけ `production` のままになる

**本文**（ステップ1 と同じ Markdown。[tools/step2-view.mjs](tools/step2-view.mjs) でプレビューを開き、`<b>` の中に入った文字を拾った）

| 送り方 | 保存（`content.raw`） | 表示 |
|---|---|---|
| Markdown のまま | Markdown のまま | `## コードブロック` が `<p>` の文字、```` ``` ```` が `“``、`"hello"` が `“hello”`、`-` が `–`。`` `<b>` `` はタグとして効き、`<b>` の文字は消え、閉じないまま記事の外（書いた人・コメント欄・「Logged in as admin.」・フッター）まで 22 か所が `<b>` の中に入った |
| 手元で HTML にして（`marked`） | HTML | 見出し・`<pre><code class="language-go">`・`<code>&lt;b&gt;</code>`。`<b>` の中は 0 か所 |

- WordPress の本体は Markdown を知らず、`content` を HTML として扱う。表示の時に `wpautop`（空行で `<p>`・改行で `<br>`）と `wptexturize`（引用符・ダッシュを組版用の文字に）をかける。管理者は `unfiltered_html` を持つので、送った `<b>` は消毒されずに残る
- はてなは Markdown を受けて表示の HTML を自分で作る（ステップ1）。WordPress へは、送る側が HTML にしてエスケープまで済ませる。ブロックエディタ（Gutenberg）の編集画面で開くと、この HTML は 1 つの「クラシック」ブロックになる
- 2 回目の送信は `POST /posts/{id}` で更新し、下書きは 1 件のまま（200、版の `revision` が 1 行増える）。ID は `wp_posts` の連番で、記事・自動の下書き（管理画面を開くとできる）・ナビゲーション・版が同じ連番を使うので、記事の ID は飛ぶ
- 1 回の送信は手元で約 30 ms（はてなは 250〜370 ms）
- wp-cli のイメージの `wp db query` は、MariaDB のクライアントが MySQL 9 の `caching_sha2_password` を読めずに失敗した。DB は `db` のコンテナの `mysql` で見る

## ステップ3: 更新

古い版の WordPress を別のプロジェクト（`docker compose -p day84old`、8086）で立てて測った。[wp/compose.yaml](wp/compose.yaml) は `WP_IMAGE`・`WP_PORT` で差し替えられるようにした。道具は [tools/step3-wp.sh](tools/step3-wp.sh)（day84old に wp-cli）・[tools/step3-top.sh](tools/step3-top.sh)（版と generator）・[tools/step3-poll.mjs](tools/step3-poll.mjs)（コマンドの前後 2 秒も含めて 0.05 秒ごとにトップページを取る）・[tools/step3-kill.sh](tools/step3-kill.sh)（更新の途中で wp-cli を止める）。

**イメージだけ新しくしても、本体は変わらない**

| | イメージの中の本体（`/usr/src/wordpress`） | ボリュームの本体・generator |
|---|---|---|
| `wordpress:6.8-php8.4-fpm` で入れた | 6.8.3 | 6.8.3 |
| イメージを `wordpress:php8.4-fpm`（7.2）にして php を作り直した | 7.2 | **6.8.3** |
| `wp core update`（12.6 秒）の後 | 7.2 | 7.2 |

- 公式イメージの entrypoint は、`index.php` と `wp-includes/version.php` がない時だけ本体をボリュームへコピーする。2 回目からは何も出さずに、ボリュームの古いファイルで動く。イメージを替えて変わるのは PHP（8.4.15 → 8.4.28）だけ。day6 の Go のように「イメージを替えれば中身が替わる」のは、本体をボリュームに置かない構成の時だけ
- 根っこは、WordPress が本体（コード）・プラグイン・アップロード（データ）を同じ `/var/www/html` に混ぜ、動いている本体が自分のファイルを書き換える前提だから。毎回イメージでコピーするとユーザーの `wp core update`・プラグイン・画像が消えるので、entrypoint は空の時だけにしている。本体をイメージから来させたいなら、ボリュームを `/var/www/html/wp-content` だけに絞る（本番の構成。この時はイメージを替えれば本体も替わる）
- `wp core update` は、ファイルを替えても DB を上げなかった。`wp core update-db` で db version 60421 → 64486。ファイルの更新と DB の更新の間は、7.2 のファイルが古い DB で 200 を返していた

**更新の間の保守モード**（プラグイン `classic-editor` 1.6.3 → 1.7.0。自動更新は既定で off）

| | `wp plugin update` 1 回目 | 2 回目 | `wp core update` |
|---|---|---|---|
| コマンドの時間 | 3.1 秒 | 2.9 秒 | 12.6 秒 |
| 取った回数 | 97 | 93 | 209 |
| 503 | 21 | 21 | 12 |
| 503 が続いた時間 | 1.12 秒 | 1.12 秒 | 0.59 秒 |

- wp-cli の `plugin update` は、保守モード（`.maintenance`）に入ってから zip を落として展開するので、ダウンロードの間も 503（`Retry-After: 600`、「Briefly unavailable for scheduled maintenance」）を返す。本体の更新は、落として展開した後のファイルを入れ替える間だけ 503
- ダウンロードの途中で wp-cli を `docker kill` すると、`.maintenance`（`<?php $upgrading = 時刻; ?>`）が残り、`/`・`/wp-admin/`・`/wp-login.php`・`/wp-json/` がすべて 503 になった。プラグインは 1.6.3 のまま有効。`wp maintenance-mode deactivate`（ファイルを消す）で 200 に戻った
- WP は `$upgrading` から 10 分を過ぎた `.maintenance` を無視する。手で `time() - 700` と書いて置くと、ファイルが残ったまま 200 に戻った。途中で止まった更新は、管理画面にも入れない状態が最長 10 分続く

## ステップ4: 総当たりと xmlrpc.php

守りなしの `xmlrpc.php`（既定で有効。`system.multicall` と `wp.getUsersBlogs` が使える）に、1 回の POST でログイン試行をまとめて送った（[tools/step4.mjs](tools/step4.mjs)）。multicall は「複数の呼び出しを 1 要求にまとめる」機能で、昔は総当たりの増幅に使われた。

**今の WordPress（7.2）は multicall の増幅を無効にしている**

| multicall の中身（admin のパスワード） | 各呼び出しの結果（OK=認証成功・x=失敗） |
|---|---|
| 正 1 個 | 成功 |
| 正・正・正 | 3 つとも成功 |
| 誤・正 | **両方 失敗**（誤の後の正も通らない） |
| 正・誤・誤・誤・誤・正 | 最初の正だけ成功、以降すべて失敗 |

- multicall の中で一度でも認証に失敗すると、それ以降の認証は正しくても無効になる（WordPress 4.4 以降の守り）
- 1 要求に詰める数を 1・10・50・200・500 と変えても、かかる時間は一定（約 240 ms）。最初の 1 個しか実際にパスワードを計算せず、残りは短絡している。50 個・200 個を送っても、本当に試せるのは 1 回だけ

**ただし xmlrpc.php は wp-login.php 向けの limit_req をすり抜ける**（[tools/step4-throttle.sh](tools/step4-throttle.sh)。10 連打の HTTP ステータス）

| 連打する URL | 守り | 結果 |
|---|---|---|
| `wp-login.php` | `limit_req zone=login rate=5r/m burst=2`（day17 と同じ） | 200 200 200 の後すべて 503 |
| `xmlrpc.php`（1 要求 1 パスワード） | 同上（`wp-login.php` だけに効く） | 10 回とも 200 |
| `xmlrpc.php` | `location = /xmlrpc.php { deny all; }` を足す | 1 回目の後すべて 403。REST（`/wp-json/`）は 200 のまま |

- `limit_req` は URL 単位。`wp-login.php` だけを絞ると、別 URL の `xmlrpc.php` は素通りする。増幅は死んでいても、絞られないログインの口がもう 1 つ開いたまま
- 使っていなければ `xmlrpc.php` を塞ぐのが定石。塞いでも REST API は別の口なので影響しない。記録は [wp/nginx.step4.conf](wp/nginx.step4.conf)（既定の [wp/nginx.conf](wp/nginx.conf) は素のまま）

## ステップ5: バックアップと復元

メインに画像を 1 枚（`day84-sample.png`）アップロードし、本文にその画像と `?p=5` への絶対リンクを入れた下書きを足した。添付の URL は `http://localhost:8084/wp-content/uploads/2026/12/day84-sample.png`。DB は `mysqldump`（1.0 MB・`localhost:8084` が 18 箇所）、`wp-content` は tar（18 MB）で取り、別プロジェクト（`docker compose -p day84restore`、9090）の空の WordPress に戻した。スクショは [tools/step5-shot.mjs](tools/step5-shot.mjs)。

**DB と wp-content を戻しただけでは、別 URL で使えない**（`siteurl`・`home` は元の 8084 のまま）

| 見方 | 直す前 |
|---|---|
| `curl -sI http://localhost:9090/`（未ログイン） | **301 → http://localhost:8084/**（元サイトへ跳ね返る） |
| 記事を 9090 で開く（ログイン） | URL は 9090 だが、JS・CSS・admin-bar を**すべて 8084 から取りに行って失敗** |

WordPress は自分の URL を `wp_options` の `siteurl`・`home` と、記事本文・添付の `guid` に**絶対 URL で埋める**。戻した DB の中の URL が 8084 のままなので、9090 で開いても 8084 へ誘導される。

**URL を置き換える 2 通り**

| やり方 | 置換 | 直す後 |
|---|---|---|
| (a) `wp option update siteurl/home http://localhost:9090` | `wp_options` の 2 つだけ | トップは 200・記事も 9090 に収まる。だが**記事本文・画像の 8084 が 3 件残る**（画像は 8084 のまま） |
| (b) `wp search-replace http://localhost:8084 http://localhost:9090 --all-tables` | 15 件（本文 3・`guid` 11・`user_url` 1 など） | 本文も `wp_options` も 8084 が 0。**画像も 9090 から表示**（`naturalWidth=100`） |

**URL 置換は `wp search-replace` でないと、シリアライズされた値を壊す**（restore 側で確認）

| 段階 | 値 |
|---|---|
| 元 | `a:1:{s:3:"url";s:21:"http://localhost:8084";}`（`s:21` = 21 バイト） |
| `mysql` の `REPLACE()` で `:8084`→`:90` | `…s:21:"http://localhost:90";}`（**長さは 21 のまま中身は 19**） |
| `wp option get`（unserialize） | Error: Could not get option（長さが食い違い復元不能） |

- PHP のシリアライズは文字列の長さ（`s:21`）を値の前に持つ。`mysql` の `REPLACE()` や sed は中身だけ縮め、長さを直さないので、widget・プラグインの設定（シリアライズされた値）が壊れる
- `wp search-replace` は、値を解いて置換し、長さを直して再シリアライズする（出力の `PHP` 列）。だから URL 変更・サイト引っ越しはこれを使う。バックアップは「DB＋`wp-content`＋（別 URL なら）URL 置換」で 1 組

## ステップ6: キャッシュ

記事のページを nginx の `fastcgi_cache` で HTML のまま置き、PHP・MySQL を通さないようにした（day17 ステップ9 と同じ。記録は [wp/nginx.step6.conf](wp/nginx.step6.conf)）。`X-Cache` ヘッダーで HIT / MISS / BYPASS を確かめ、`ab -n 500 -c 10`（トップページ）で比べた。

| | キャッシュあり（HIT） | キャッシュなし（PHP+MySQL 毎回） |
|---|---|---|
| 1 秒あたり | 1552 req/s | 108 req/s |
| 1 リクエスト（mean） | 6.4 ms | 92.7 ms |
| 99% 以内 | 20 ms | — |

- 約 14 倍。PHP の実行と DB の問い合わせが丸ごと消え、nginx が保存した HTML を返すだけになる
- **ログインしている人にはキャッシュを出さない**: `wordpress_logged_in`・`comment_author`・`wp-postpass` の Cookie があれば bypass・no_cache で素通りさせ、PHP に行かせる。出すと、他人がログイン済みの管理バー付きの HTML を受け取ってしまう。ログイン Cookie 付きの要求は `X-Cache: BYPASS` だった
- POST（コメント投稿など）とクエリ付きもキャッシュしない。記事を直しても、保存した HTML は cache_valid の 10 分は古いまま（WordPress 側からキャッシュを消す仕掛けがないため）。更新の反映とキャッシュの寿命はこのトレードオフ

## ステップ7: まとめ

### はてなブログ（SaaS）と WordPress（自分で動かす）と静的サイト

リポジトリの Markdown から下書きを送る所は同じでも、その後の運用で払うものが違う。

| 観点 | はてなブログ | WordPress（手元） | 静的サイト（day20・82） |
|---|---|---|---|
| 送り方 | AtomPub（XML・Basic） | REST（JSON・アプリパスワード） | git push |
| ID を誰が振るか | サーバー（手元で覚える） | サーバー（連番、記事以外も使い飛ぶ） | ファイルのパス＝ID |
| 本文の変換 | Markdown を受けて HTML ははてなが作る | 送る側が HTML にしてエスケープまで | ビルドで HTML に |
| 1 件送る時間（実測） | 250〜370 ms | 約 30 ms（手元） | — |
| 更新 | はてな | 本体が自分のファイルを書き換える（イメージを替えても本体は替わらない）。数秒 503、途中で止まると最長 10 分落ちる | 置き換えるだけ |
| 総当たり | はてな | wp-login は limit_req で絞れるが xmlrpc は別口（塞ぐ） | ログインの口がない |
| バックアップ | はてな（＋エクスポート） | DB＋wp-content＋（別 URL なら）search-replace | ファイルそのもの |
| 速さ | はてな | 素は 108 req/s、fastcgi_cache で 1552 req/s（約14倍） | 最初から静的 |
| 向く条件 | 書くことに集中・読者の場所が欲しい | 画面で書く人が多い・機能を足したい | 書く人が開発者・守る手間を 0 に |

**実測の芯**: WordPress の「自由さ」は、本体がコードとデータを 1 ディレクトリに混ぜ、動きながら自分を書き換える設計から来る。それが更新の止まり・絶対 URL の埋め込み・xmlrpc の口・キャッシュの無効化という運用を生む。はてなはそれを運営会社が引き受ける代わりに、できることと持ち出し方が枠の中に収まる。

### 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| AtomPub で同じ記事を 2 回送ると | 題も本文も同じ下書きが 2 件。ID はサーバーが振るので、覚えて PUT しないと重複する |
| WP に Markdown をそのまま送ると | HTML として扱われ記号のまま。`<b>` がタグとして効き記事の外まで崩れる。手元で HTML にして送る |
| アプリパスワードは HTTP で使えるか | production では wp-cli で作れても REST は 401。HTTPS か local でないと認証に使われない |
| イメージを新しくすると本体も新しくなるか | ならない。ボリュームの本体が残る。版を上げるのは wp core update |
| 更新中にサイトは止まるか | 数秒 503。途中で止まると .maintenance が残り最長 10 分、管理画面まで落ちる |
| xmlrpc の multicall で総当たりが増幅するか | 7.2 では無効化済み（最初の1個しか計算しない）。ただし xmlrpc 自体は limit_req をすり抜ける別口 |
| 別 URL に復元して開けるか | 開けない。siteurl が元のまま 301 で跳ね返る。search-replace で URL を置換する |
| キャッシュでどれだけ速くなるか | 約14倍。ログイン等の Cookie があれば bypass する |

### 後片付け

はてなの下書き 3 件を削除、前付けの記事 ID を削除。WordPress のコンテナ・ボリューム・バックアップのファイルを削除。記録として残すもの: 投稿のスクリプト（[tools/hatena.mjs](tools/hatena.mjs)・[tools/wp.mjs](tools/wp.mjs)・[tools/post.mjs](tools/post.mjs)）、Markdown の記事（[posts/](posts/)）、WordPress の構成（[wp/compose.yaml](wp/compose.yaml)・[wp/nginx.conf](wp/nginx.conf)）とステップ4・6 の設定（[wp/nginx.step4.conf](wp/nginx.step4.conf)・[wp/nginx.step6.conf](wp/nginx.step6.conf)）、計測のスクリプト（`tools/step*`）。
