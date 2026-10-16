# day20: Jamstack（Astro）で掲示板

Webスタックの変遷の6つ目（2010年代後半〜）。day19 と同じ掲示板を、**ビルドの時に HTML を作って配る**形にする。一覧のページは Astro が API を読んで事前に作り、配るのは静的ファイルだけ。動く部分（投稿・削除）だけを React の島（Islands）で載せる。最後に Cloudflare Pages（CDN）に載せる。基準線は day19（MERN の SPA）。

## ステータス

進行中

## 位置づけ

- nginx（8088）が `site/releases/current/` の静的ファイルを返し、`/api/` だけ Express（day19 の API をそのまま）→ MongoDB（27019）へ
- ビルドは compose の `build` サービス（常駐しない）が `api:3000` を読んで行う
- Docker Compose で手元だけ（`127.0.0.1`）。ステップ5で Cloudflare Pages へ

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

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 事前に作った HTML で、SPA の「最初が空」「JS が動くまで何も出ない」がどう変わるか | HTML に投稿20件が入り、JS は0本。1往復で出る（1）。投稿フォームを React の島にすると、React 本体で JS は day19 とほぼ同じ 223KB に戻る。一覧は JS なしで出る（2） |
| 投稿のたびにページを作り直す必要があるか。どこまで古くてよいか | 再ビルドまで出ない（1）。（3） |
| ビルドの時に API が止まっていたら何が起きるか | 古いページまで消えて 403。別フォルダに作って付け替える形にした（1） |
| 静的ページでのエスケープと XSS。ビルドの時に入った悪い投稿はどうなるか | （4） |
| CDN に載せると、キャッシュ・デプロイ・API の置き場所はどうなるか | （5） |
