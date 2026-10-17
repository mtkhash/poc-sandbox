# day20: Jamstack（Astro）で掲示板

Webスタックの変遷の6つ目（2010年代後半〜）。day19 と同じ掲示板を、**ビルドの時に HTML を作って配る**形にする。一覧のページは Astro が API を読んで事前に作り、配るのは静的ファイルだけ。動く部分（投稿・削除）だけを React の島（Islands）で載せる。最後に Cloudflare Pages（CDN）に載せる。基準線は day19（MERN の SPA）。

## ステータス

完了（2026-10-17）

## 位置づけ

- nginx（8088）が `site/releases/current/` の静的ファイルを返し、`/api/` だけ Express（day19 の API をそのまま）→ MongoDB（27019）へ
- ビルドは compose の `build` サービス（常駐しない）が `api:3000` を読んで行う
- 投稿・削除のたびに、API が builder（ビルドフック）を呼んで作り直す（ステップ3）
- Docker Compose で手元だけ（`127.0.0.1`）。静的ページだけを Cloudflare Pages（`day20-bbs.pages.dev`）にも上げる（ステップ5）

## 進め方

1=準備と一覧ページのビルド、2=投稿・削除を React の島に、3=投稿したのに古いページが出る問題と再ビルド、4=エスケープ・XSS とビルド時間、5=Cloudflare Pages（CDN・デプロイフック）、6=まとめ

## ステップ1: 準備と一覧ページのビルド

**Astro 7.4**・Node.js 24。`site/node_modules/` は 157 パッケージ・141MB（ビルドの時だけ使い、配るものには入らない）。

```sh
docker run --rm -v "$PWD/site":/site -w /site node:24-alpine npm install --package-lock-only
docker compose up -d --build
docker compose run --rm build   # site/build.sh。API から全件を読み、ページを書き出す
```

**ページの作り方（[site/src/pages/[...page].astro](site/src/pages/[...page].astro)）**: `getStaticPaths` で API を `?before=` でたどって全件を読み、`paginate` で20件ずつ `/`・`/2/`・`/3/` に分ける。45件で3ページ、0.6秒。`{p.body}` はビルドの時にエスケープして HTML に書く。

| | day19（SPA） | day20（Astro） |
|---|---|---|
| 最初の HTML | 465B。`<div id="root">` だけ | 5.0KB。投稿20件が入っている |
| JS | 222KB（gzip 69KB）。動くまで何も出ない | **0本**。CSS も HTML の中に入る |
| 一覧を出すまで | HTML → JS → `/api/posts` の3往復 | HTML の1往復 |
| 応答（nginx 経由、200回の中央値） | `/api/posts` 2.9ms | `/` 1.8ms（ファイルを返すだけ） |
| ページの URL | 1つ（どのパスも index.html） | ページごとにファイル。ないものは 404 |

nginx のメモリは 7.6MB（API は 56MB、MongoDB は 409MB。ステップ5で両方を手放せるかが論点）。

**投稿してもページは変わらない**: ビルドの後に API で投稿すると、`/api/posts` には出るが、`/` には再ビルドするまで出ない。ページの右上に「何時にビルドしたか」を出して確かめた（ステップ3で扱う）。

**ビルドが失敗すると、古いページまで消えた**: API を止めてビルドすると `fetch failed` で失敗し、`astro build` が最初に `dist/` を空にしていたので、サイトが **403**（中身のないフォルダ）になった。day17 の「止めずに入れ替える」と同じく、[site/build.sh](site/build.sh) で `releases/<時刻>/` に作り、成功した時だけ `current` のリンクを `mv -T`（rename）で付け替える。失敗した時は作りかけを消し、終了コード1で止まり、前の版を配り続けた。古い版は3つ残す（戻す時に使う）。

**末尾の `/`**: 既定では Astro のリンクが `/2` で、nginx がフォルダとみなして `/2/` へ 301 を返し、1往復増えた。しかも `Location` が `http://localhost/2/`（nginx の listen の 80 番で組み立て、外の 8088 が抜けた）。Astro を `trailingSlash: 'always'`（リンクが `/2/`）にし、nginx を `absolute_redirect off`（`Location: /2/`）にした。

## ステップ2: 投稿・削除を島にする

**@astrojs/react 7.1**・React 19.3。`.jsx` の部品は、`client:*` を付けた時だけブラウザで動く島になる。付けなければ、ビルドの時に HTML にして終わる（フォームの見た目は出るが、押しても何も起きない）。

- 投稿フォーム（[site/src/components/PostForm.jsx](site/src/components/PostForm.jsx)）: day19 の `App.jsx` から一覧を読む部分を抜いたもの。`client:load`（開いたらすぐ動かす）。送った投稿は、一覧に載る次のビルドまで、この島の中にだけ出す（再読み込みで消える）
- 削除ボタン: 最初は投稿ごとに React の島（`client:visible`。画面に入った時に読む）にした。素の `<script>` 1本でページ全体のクリックを受ける形に替えた（Astro がビルドの時にまとめ、小さいので HTML に埋め込んだ）

| 1ページ目 | HTML | JS（gzip） |
|---|---|---|
| ステップ1（島なし） | 5.0KB | 0 |
| 投稿フォーム・削除ボタンとも React の島（21個） | 18.9KB | 223KB（71KB） |
| 投稿フォームだけ React、削除は素の `<script>` | 12.8KB | 223KB（70KB）＋埋め込み 1KB 未満 |
| 投稿フォームの `client:load` を外す | 7.3KB | 埋め込みの1KB 未満だけ |
| day19（SPA） | 0.5KB | 222KB（69KB） |

島1つごとに、どの JS を読むか・props を書いた `<astro-island>`（約 400B）が HTML に付いた。島を2種類にしても、**React 本体（`client.js` 213KB）は丸ごと付いてくる**ので、JS の量は day19 とほぼ同じ。島で JS が減るのは、島のない部分（一覧）だけになる。React を使わない動き（削除）を素の JS にすれば、本体は読まない。

ブラウザ（Playwright 1.64 の Chromium）で確かめた: JS を切っても一覧の20件とフォームが出る（day19 は空）。JS ありでは、HTML と JS 3本（PostForm・React 本体・react）を読み、島が動くまで 745ms。投稿は 201 で島に出て、再読み込みすると一覧にも島にもない。削除は prompt → 違うキーで 403 の alert。

## ステップ3: 古いページと再ビルド

**ビルドフック**（Netlify・Cloudflare Pages の Deploy Hook を手元で真似たもの）: [builder/hook.js](builder/hook.js) が `POST /hook` を受けて `build.sh` を走らせる。API は投稿・削除の応答を返した後に、投げっぱなしで呼ぶ（フックが止まっていても投稿は成功し、ログに `build hook: fetch failed` が出る）。

| 投稿から `/` に出るまで | 秒 |
|---|---|
| 毎回 `npm ci` する | 12〜14（`npm ci` 8.9 秒・ビルド約2秒） |
| ロックファイルが変わった時だけ `npm ci` | 2.5 |

**10件を同時に投稿した時**:

| | ビルドの回数 | フックが働いた時間 | 結果 |
|---|---|---|---|
| 来た数だけ同時にビルド | 10（9が失敗） | — | **404** |
| ＋ `flock` で1本ずつ | 10 | 約19.5秒 | 正しい |
| ビルドの最中に来た分を1回にまとめる | 2 | 約4.5秒 | 正しい |

全部が `/` に出るまでは、どれも約2秒（最初のビルドが10件とも読めた）。同時に走らせた時は、同じ秒に始まって出力先 `releases/<秒>` が同じになり、互いのファイルを消し合った。成功した1本が `current` を付け替えた後、失敗した側の後片付け（ステップ1の `trap`）が同じフォルダを消し、`current` が消えたフォルダを指した。`build.sh` に `flock`（同時に1本）と名前へのプロセス番号を足し、フック側では「ビルドの最中に来た依頼は、終わった後に1回だけ」とまとめた。

**ビルドの後の投稿を島が読み足す**: 1ページ目のフォームの島に、ビルドした時の最新の `_id` を渡す。島は開いた時と投稿した後に `/api/posts` を読み、それより新しいものだけを一覧の上に出す（ObjectId は同じ長さの16進数なので、文字列の比較で作った順になる）。ビルダーを止めて投稿しても、再読み込みで島に出た。再開して次のビルドが済むと、HTML の一覧に入り、島の分は0件になった（重ならない）。代わりに、1ページ目を開くたびに API を1回呼ぶ（Jamstack の「見る時にサーバーが要らない」が1ページ目では崩れる）。

## ステップ4: エスケープ・XSS とビルド時間

### XSS

`<img src=x onerror="alert(1)">`・`</script><img src=x onerror=alert(3)>` などを投稿し、ビルドした1ページ目を Chromium で開いて alert を数えた。ページの書き方を一時的に変えて比べた。

| 書き方 | 出たもの | alert |
|---|---|---|
| `<p>{p.body}</p>`（いまの書き方） | `&lt;img src=x onerror=&quot;…` | なし |
| `<p set:html={p.body} />`（React の `dangerouslySetInnerHTML` に当たる） | `<img …>` がそのまま | **出た** |
| `<script type="application/json" set:html={JSON.stringify(data)} />` | JSON は正しいが、本文の `</script>` で script が終わり、続きが HTML になる | **出た**（`alert(3)`） |
| `<script define:vars={{ posts }}>` | `<` を `<` にして埋め込む | なし |
| 島（React）が API から読んで出す新着 | React の `{}` | なし |

day19 の XSS は見た人のブラウザで毎回起きたが、ここでは**ビルドの時に HTML ファイルに書き込まれ**、全員に同じファイルが配られる。悪い投稿を API で消すと、フックの再ビルドで `current` からは消えたが、残している古い版の1つにはまだ入っていた（古い版に戻すと戻ってくる）。

### 件数とビルド時間

DB に直接入れて、`docker compose run --rm build` を測った（[site/src/lib/posts.js](site/src/lib/posts.js) が読み込みの時間をログに出す）。

| 投稿 | API の呼び出し | 読み込み | ページ | ページを作る | ビルド全体 | 出力 |
|---|---|---|---|---|---|---|
| 115 | 6 | 0.05秒 | 6 | 0.5秒 | 約3秒 | 9ファイル |
| 1万 | 500 | 0.8秒 | 500 | 4.3秒 | 7.0秒 | 503ファイル・8MB |
| 10万 | 5000 | 3.8秒 | 5000 | 32.8秒 | 35.8秒 | 5003ファイル・78MB |

件数にほぼ比例する。10万件では、投稿のたびにフックが約37秒のビルドを走らせ、表示もそれだけ遅れる。しかも1件足すと **5001ページの全部の中身が変わった**（「新しい順に20件ずつ」で番号を振るので、全ページが1件ずつずれる）。変わったページだけを作り直す・CDN に古いページを覚えさせる、が成り立たない。番号を古い方から振れば、過去のページは変わらなくなる。

## ステップ5: Cloudflare Pages

手元でビルドした `releases/current` を、**wrangler 4.151**（`site/package.json` の devDependencies。Homebrew 版は 4.149 で遅れていた）の `pages deploy` で上げる（Pages のビルドは使わない）。API と DB は手元に置いたまま、外に出さない。

- トークン: Custom token で **Account – Cloudflare Pages – Edit の1行だけ**・自分のアカウントだけ・期限は翌日まで。`CLOUDFLARE_ACCOUNT_ID` も渡せば、アカウントを調べる権限は要らない
- 渡し方: gitignore した `.env.cloudflare` を、自分のシェルで `(set -a; . ./.env.cloudflare; docker compose run --rm deploy)`。compose には変数名だけを書く（値を書かないと、実行したシェルの値を渡す）
- npm 11 が、esbuild・workerd のインストールの時のスクリプト（OS 用のバイナリを取ってくる）を「`allowScripts` にない」と警告した。許可しなくても `pages deploy`（Functions なし）は動いた

| | 1回目（そのまま） | 2回目（直した後） |
|---|---|---|
| `/nope`・`/api/posts` | **index.html が 200**（404.html がないと SPA とみなす） | 404（`404.astro` を足した） |
| 島の `GET /api/posts` | HTML を JSON として読み、拾われないエラー | 404 で諦める（JSON でなければ諦める処理も足した） |
| 投稿 `POST /api/posts` | 405 | 405（「送れませんでした（405）」と出る） |
| `/_astro/*.js` | `max-age=0, must-revalidate` | `max-age=31536000, immutable`（[site/public/_headers](site/public/_headers)） |
| HTML | `max-age=0, must-revalidate` | 同じ（毎回確かめ直す） |
| `/2` | `308 → /2/`（相対の URL） | 同じ |

一覧の20件は、API がなくても出た（静的な HTML）。手元の nginx にも `error_page 404 /404.html` を足した。

**デプロイごとの URL**: `https://<8桁>.day20-bbs.pages.dev` がデプロイのたびにでき、本番（`day20-bbs.pages.dev`）は最新に切り替わる。できた直後はデプロイごとの URL の TLS が `handshake failure`（ブラウザでは「サポートされていないプロトコル」）で失敗し、こちらは何もせずに約10分で通った。`*.day20-bbs.pages.dev` を含む証明書（Let's Encrypt）が、プロジェクトを作った後に発行されるまでの間だった。**1回目の URL は2回目の後も古い版を配り続けた**（`/nope` が 200 のまま。`x-robots-tag: noindex` 付き）。消した投稿も、古いデプロイの URL には残る（ステップ4の古い版と同じ）。

**応答**（手元の Mac から、20回の中央値。curl は毎回つなぎ直す）: 手元の nginx 2ms、Pages 66〜70ms（東京の拠点 `NRT`。TCP 9ms・TLS 27ms を含む）。手元より遅いのは当然で、CDN の利点は遠くの利用者にも近くの拠点から返せること。

**投稿を CDN に反映するには**: ステップ3のフックの後に `pages deploy` も走らせる必要がある。トークンをビルダーに持たせるか、Pages 側でビルドする（その場合、Cloudflare のビルド環境から API に届くよう、API を公開する必要がある）。

## ステップ6: まとめ

### day15〜20 を並べる

| | day15 CGI | day16・17 素の PHP | day18 MVC（Laravel） | day19 MERN | day20 Jamstack |
|---|---|---|---|---|---|
| HTML を作る時 | リクエストのたび | リクエストのたび | リクエストのたび | ブラウザで、JS が動いてから | **ビルドの時に1回** |
| 見る時に動くもの | Apache＋Perl のプロセス | Apache・nginx＋PHP | nginx＋PHP-FPM | nginx＋Node（API） | **ファイルを返すだけ**（CDN） |
| 最初の HTML | 中身入り | 中身入り | 中身入り | 空（JS 222KB） | 中身入り（JS 0〜223KB は島しだい） |
| エスケープ | 自分の関数 | `htmlspecialchars` | Blade | React（ブラウザ） | Astro（ビルドの時）・島は React |
| 投稿が見えるまで | すぐ | すぐ | すぐ | すぐ | **次のビルドまで**（フックで2.5秒。10万件なら約36秒） |
| 悪い投稿の残り方 | 表示のたびに出力 | 同じ | 同じ | 同じ | **ファイルに焼き付く**。古い版・古いデプロイの URL に残る |
| 置き場所 | レンタルサーバー | レンタルサーバー・VPS | VPS・PaaS | VPS・PaaS | **CDN**（API は別の場所に要る） |

コードは、ページ 57行・島 70行・API を読む 19行・ビルドとデプロイとフックで 65行（day19 の画面は 89行）。

| | 楽になった | 追いにくくなった・新しい落とし穴 |
|---|---|---|
| 表示 | 最初から中身がある。JS なしでも一覧が出る。見る時はファイルを返すだけで、2ms（手元）・CDN の拠点から | 動く部分を React の島にすると、本体 213KB で JS は day19 とほぼ同じ。島ごとに HTML も約400B 増える |
| 更新 | — | 投稿してもページは古いまま。ビルドフック・同時のビルドの抑え（`flock`・依頼をまとめる）・島での読み足しが要る。まとめないと 404 になった |
| ビルド | 失敗しても前の版を配り続けられる（作ってから付け替える） | Astro は出力先を最初に空にする。件数に比例して遅くなり、新しい順の番号では1件で全ページが変わる |
| 安全 | `{}`・`define:vars` はエスケープする | `set:html`・JSON の `<script>` 埋め込み（`</script>`）で XSS。消しても古い版に残る |
| 公開 | サーバー・TLS の運用を CDN に任せられる。デプロイごとに URL ができ、戻すのも速い | 404.html がないと何でも 200。ハッシュ付きの JS も既定は `max-age=0`。API はどこかで動かす必要がある |

**次の時代へ**: Jamstack は「ページを全部作り置き、API は別に置く」。件数が増えると全部を作り直すのが重く、API の置き場所も宙に浮いた。サーバーレス・エッジ＋BaaS（Next.js・Cloudflare Workers・Supabase など）は、ページを必要な分だけ作り直し（ISR）、API をエッジの関数と BaaS に任せて、この2つを埋める。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 事前に作った HTML で、SPA の「最初が空」「JS が動くまで何も出ない」がどう変わるか | HTML に投稿20件が入り、JS は0本。1往復で出る（1）。投稿フォームを React の島にすると、React 本体で JS は day19 とほぼ同じ 223KB に戻る。一覧は JS なしで出る（2） |
| 投稿のたびにページを作り直す必要があるか。どこまで古くてよいか | 再ビルドまで出ない（1）。ビルドフックで投稿から2.5秒。同時のビルドは1本にまとめないと壊れた（404）。ビルドの後の分は島が API から読み足す（3） |
| ビルドの時に API が止まっていたら何が起きるか | 古いページまで消えて 403。別フォルダに作って付け替える形にした（1） |
| 静的ページでのエスケープと XSS。ビルドの時に入った悪い投稿はどうなるか | `{}` と `define:vars` はエスケープした。`set:html` と JSON の `<script>` 埋め込みで alert が出た。消しても古い版に残る（4） |
| 件数が増えるとビルドはどうなるか | 10万件で約36秒・5000ページ・78MB。1件足すと全ページが変わった（4） |
| CDN に載せると、キャッシュ・デプロイ・API の置き場所はどうなるか | 404.html がないと何でも index.html が 200。ハッシュ付きの JS も既定は max-age=0 で、`_headers` で直した。デプロイごとの URL に古い版が残る。API は別に置く必要がある（5） |

## 後片付け

- `docker compose down` でコンテナを消した（ボリューム `db-data` は残す。消すなら `down -v`）。`site/node_modules`（wrangler を足して 346MB）と、テストに使った Playwright のイメージも消した
- Cloudflare 側（自分で行う）: Pages のプロジェクト `day20-bbs` の削除（古いデプロイの URL もまとめて消える）、API トークンの削除、`.env.cloudflare` の削除
