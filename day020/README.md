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

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 事前に作った HTML で、SPA の「最初が空」「JS が動くまで何も出ない」がどう変わるか | HTML に投稿20件が入り、JS は0本。1往復で出る（1） |
| 投稿のたびにページを作り直す必要があるか。どこまで古くてよいか | 再ビルドまで出ない（1）。（3） |
| ビルドの時に API が止まっていたら何が起きるか | 古いページまで消えて 403。別フォルダに作って付け替える形にした（1） |
| 静的ページでのエスケープと XSS。ビルドの時に入った悪い投稿はどうなるか | （4） |
| CDN に載せると、キャッシュ・デプロイ・API の置き場所はどうなるか | （5） |
