# day84 はてなブログと WordPress の運用

リポジトリの Markdown を、はてなブログ（AtomPub）と手元の WordPress（REST API）に下書きとして送り、WordPress を自分で動かす時の運用（更新・総当たり・バックアップ・キャッシュ）を day6・day17 と比べる。

ステップ: 1=はてなブログに AtomPub、2=WordPress に REST、3=更新、4=総当たり、5=バックアップと復元、6=キャッシュ、7=まとめ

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
