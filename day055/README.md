# day55: SNS: 画像の添付

## ステータス

完了

投稿に画像を添える。画像の本体は Go を通さず、署名付きの URL（presigned URL）でブラウザからストレージへ直に置く。置かれた物は信じずに隔離し、Go が中身を確かめて作り直した物だけを配る。コードは [products/sns/](https://github.com/mtkhash/poc-sandbox/tree/day55/products/sns/) を直す。

## 進め方

1=S3 互換のストレージと presigned PUT・POST、2=中身で種類を確かめる・隔離から公開へ、3=サムネイルとデコード爆弾、4=EXIF（位置情報）と向き、5=投稿に結ぶ・使われていない画像を消す、6=見せ方（鍵アカウント）と画面、7=まとめ。

```sh
cd products/sns && docker compose --profile web up -d --build   # storage（RustFS、9100・管理画面 9101）が増えた
python3 day055/step1.py                                          # 署名で何が縛れるか
UPLOAD_TTL=5s docker compose up -d api && python3 day055/step1.py expire
sh day055/step1-check.sh                                         # 置かれた物・CORS・期限で消す決まり
(cd day055/makeimg && go run .)                                  # 試す画像を makeimg/out/ に作る
python3 day055/step2.py                                          # 中身で種類を確かめる
LAB_UPLOAD_PAUSE=3s [LAB_UPLOAD_NO_IF_MATCH=1] docker compose up -d api && python3 day055/step2.py race   # ※
python3 day055/step3.py                                          # 書き直す・爆弾を上限で断る
UPLOAD_MAX_PIXELS=off docker compose up -d api && python3 day055/step3.py bomb bomb-gray.png   # ※ 上限なし（bomb-rgba.png は api が落ちる）
(cd products/sns/api && go test ./internal/social/internal/adapter/imaging/ -bench . -benchtime 5x)
(cd day055/makeimg && go run . exif) && python3 day055/step4.py  # GPS と向きの入った写真。macOS の ImageIO で読み比べる
(cd products/sns/api && go test ./internal/social/internal/adapter/imaging/ -run '^$' -fuzz FuzzOrientation -fuzztime 20s)
(cd products/sns/api && go test ./internal/social/internal/adapter/s3/ -bench .)
UPLOAD_UNUSED_AFTER=5s UPLOAD_SWEEP_EVERY=2s docker compose up -d api && python3 day055/step5.py   # 投稿に結ぶ・消す（fail でストレージを止める）
python3 day055/step5-versions.py                                 # v2・v1 での見え方
python3 day055/step6.py                                          # 鍵アカウントと署名した GET
MEDIA_URL_WINDOW=10s MEDIA_URL_TTL=15s docker compose up -d api && python3 day055/step6.py short   # 期限切れと BFF の作り置き
(cd day055/ui && npm install && node post.mjs)                   # 画面から投稿（Playwright）
```

※ の実験の口（`LAB_UPLOAD_*`・`UPLOAD_MAX_PIXELS=off`）と、フォームの POST の署名は、ステップ7で外した。※ と step1.py・step2.py を流す時は、ステップ6のコミット（`8608f46`）に戻す。

## ステップ1: presigned PUT と POST で何が縛れるか

MinIO は 2025 年に公式のイメージの配布をやめていたので、S3 互換のストレージは RustFS 1.0.4（Apache-2.0）にした。Go は aws-sdk-go-v2 で署名する。

- `POST /uploads`（`contentType`・`size`）で、Go が置き場所 `<利用者 id>/<UUIDv7>` を決め、隔離のバケツ `sns-incoming` への PUT と POST の2つの形で署名して返す（応答は 1649 バイト）
- 署名には宛先のホスト名が入るので、Go からの操作（`storage:9000`）とブラウザに渡す URL（`localhost:9100`）とでクライアントを2つ持つ
- バケツ・CORS（画面のオリジンだけ）・1日で消す決まりは、手元だけ起動の時に Go が作る（`STORAGE_SETUP=1`）

署名は HMAC の計算だけなので、つながらない宛先（`127.0.0.1:1`）でも作れて、1回あたり約 19µs（PUT 18.8µs・POST 19.4µs、約 27KB・約 380 回の確保）だった。API の往復を含めた発行は中央値 2.1ms。10MB の PUT（197ms）では、Go を通ったのは発行の 1649 バイトだけだった。

| 試したこと | 予想 | 結果 |
|---|---|---|
| 署名どおりに PUT（10MB） | 200 | 200 |
| PUT: 同じ URL で2回目 | 200（上書き） | 200（上書き） |
| PUT: パスを書き換え | 403 | 403 `SignatureDoesNotMatch` |
| PUT: Content-Type を `text/html` に | 403 | 403 `SignatureDoesNotMatch` |
| PUT: 1MB で署名して 20MB（20MB と名乗る） | 通る（大きさは縛れない） | **403** `SignatureDoesNotMatch` |
| PUT: 1MB で署名して 0.5MB | 通る | **403** |
| PUT: 1MB と名乗ったまま 20MB を送る | — | 1MB で読むのをやめて切断。**最初の 1MB は置かれた** |
| POST: 中身が HTML、Content-Type は `image/jpeg` | 204 | 204。置かれた物は `image/jpeg`・52 バイト |
| POST: 同じ送り先で2回目 | — | 204（上書き） |
| POST: 上限 10MB を超える 11MB | 400 | 400 `EntityTooLarge` |
| POST: Content-Type を `text/html` に | 403 | **400** `InvalidPolicyDocument` |
| 期限切れ（PUT・POST） | 403 | 403 `AccessDenied` |
| 署名なしで GET | 403 | 403 |
| CORS（`localhost:8100` / ほかのオリジン） | 設定がないと止まる | 200 と許可のヘッダー / 403 |

外れたのは PUT の大きさで、aws-sdk-go-v2 は `ContentLength` を渡すと `Content-Length` を署名するヘッダーに入れる。このため PUT は「ちょうど何バイト」と縛れ、POST は「何バイトまで」の範囲で縛れる。名乗る種類（Content-Type）はどちらでも縛れるが、中身は縛れない。HTML が `image/jpeg` として置かれ、そのまま返る。同じ送り先は期限まで何度でも使えて後勝ちになる。このため、置かれた物はステップ2で確かめるまで配らない。

## ステップ2: 中身で種類を確かめ、隔離から公開へ

置いた後にブラウザが `POST /uploads/{id}/complete` を呼ぶ。Go は表 `uploads`（[012_uploads.sql](https://github.com/mtkhash/poc-sandbox/blob/day55/products/sns/db/migrations/012_uploads.sql)。pending・ready・rejected）で持ち主を確かめ、隔離のバケツから先頭 512 バイトだけを Range で読み、マジックバイト（JPEG `FF D8 FF`・PNG `89 50 4E 47…`・WebP `RIFF….WEBP`）で種類を決める。合格なら公開のバケツ `sns-media` へ、Go が決めた Content-Type で写して隔離から消す。不合格なら 422 で隔離から消す。

| 試したこと | 予想 | 結果 |
|---|---|---|
| `image/jpeg` を名乗った HTML | 422 | 422。隔離から消えた |
| 本物の JPEG（730KB）で Go が読む量 | 数百バイト | 512 バイト |
| `image/jpeg` を名乗った PNG | 200、png で公開 | 200。公開の Content-Type は `image/png` |
| JPEG の後ろに HTML（polyglot） | 通る | 通る。公開された物の末尾に `<script>` が残る |
| 先頭だけ WebP の壊れた物 | — | 通る |
| 置く前に complete | — | 409 |
| 他人の id で complete | 404 | 404 |
| 同じ id でもう一度 | — | 200（同じ結果） |
| 確かめた後・写す前に差し替え（ETag の条件なし） | 確かめていない物が公開される | 公開された物の先頭が `<html><script>`、Content-Type は `image/jpeg` |
| 同じ（`CopySourceIfMatch` に ETag） | 412 で止まる | 409（ストレージの 412 を「差し替えられた」に直した）。pending のままなので、もう一度 complete すれば新しい中身を確かめる |

マジックバイトで分かるのは先頭だけなので、後ろに何がつながっていても、中身が壊れていても通る。差し替えの隙間は、ステップ1の「同じ送り先は期限まで何度でも使える」から生まれる。確かめた物と写す物を ETag で同じにすれば止まる。

## ステップ3: 書き直す（縮める）とデコード爆弾

complete は、元のファイルを写さずに、全体を1回読み（ETag を条件）、展開して表示用（長い辺 2048）とサムネイル（400）に書き直して `sns-media` の `<持ち主>/<id>/{display,thumb}.jpg` に置く（PNG は透明を残すため `.png`。Go には WebP を書く道具がないので、WebP は JPEG にする）。展開の前に `DecodeConfig` で寸法だけ読み、4000 万画素（`UPLOAD_MAX_PIXELS`）を超えれば 422。処理は [adapter/imaging](https://github.com/mtkhash/poc-sandbox/blob/day55/products/sns/api/internal/social/internal/adapter/imaging/imaging.go)。

縮め方は、4000×3000 から 2048 と 400 への2回で測ると、次のとおりだった。

| 縮め方 | 時間 | 確保 |
|---|---|---|
| NearestNeighbor | 24ms | 13MB |
| ApproxBiLinear | 61ms | 13MB |
| BiLinear | 356ms | 249MB |
| CatmullRom | 600ms | 249MB |
| 段にする（表示用は ApproxBiLinear、サムネイルは表示用から CatmullRom） | 90ms | 33MB |

`draw.Kernel`（BiLinear・CatmullRom）は縦と横を2回に分けて、その間を「縮めた幅 × 元の高さ」の float64 ×4 色で持つので、2048×3000×32 = 196MB になる。採ったのは段にする形。

| 試したこと | 予想 | 結果 |
|---|---|---|
| 4000×3000 の JPEG（730KB）を complete | 約 300ms・約 60MB | 259ms（展開 77ms・縮めて書く 144ms）・確保 49MiB。display 224KB・thumb 21KB |
| polyglot を書き直した物 | `<script>` が消える | 消えた |
| 先頭だけ WebP の壊れた物 | 422 | 422 |
| 30000×30000 の灰色の PNG（852KB）、上限あり | 422、1ms 未満 | 422、complete 全体で 36ms（多くは 3.4MB までの全体の読み込み） |
| 同じ、上限なし | 900MB 以上・数秒 | 200。確保 902MiB、展開 2.3 秒、complete 2.8 秒。コンテナのメモリの最大 918MiB |
| 30000×30000 の RGBA の PNG（3.4MB）、上限なし | 落ちる | コンテナのメモリが 2.8GiB に達して OOMKilled（終了コード 137）。再起動の決まりがないので、api は止まったまま |
| ステップ2の差し替え（ETag の条件なし） | 確かめていない物は公開されない | 公開されたのは差し替える前の JPEG を書き直した物 |

ファイルの大きさの上限（10MB）は、展開した後の大きさを縛らない。圧縮率は真っ黒な PNG で約 1000 倍。爆弾は、寸法の欄だけを読めば展開の前に断れる。書き直すと、公開する物は Go が自分で作ったバイト列だけになり、ステップ2の polyglot・壊れた画像・写す前の差し替えがまとめてなくなる。

## ステップ4: EXIF（位置情報）と向き

[makeimg](makeimg/main.go) で、GPS（35.6802, 139.7695）と Orientation = 6（表示の時に右へ 90° 回す）の EXIF を手で組み立て、JPEG の APP1 と PNG の eXIf に入れた。読み比べには macOS の ImageIO を使った（sips の `orientation` は EXIF の向きを出さなかった）。

| 物 | 予想 | 向きを直す前 | 直した後 |
|---|---|---|---|
| 隔離の元（JPEG 4000×3000・PNG 1200×900） | GPS と向きが読める | 向き 6・GPS あり | 同じ |
| display.jpg | EXIF なし・横倒し | 2048×1536、EXIF なし | 1536×2048、EXIF なし |
| thumb.jpg | 同じ | 400×300 | 300×400 |
| display.png・thumb.png | 同じ | 1200×900・400×300 | 900×1200・300×400 |

ステップ3の書き直しで EXIF はすべて落ちるので、位置情報は何も足さずに消えていた。代わりに向きの印も落ち、縦の写真が横倒しになった（ブラウザは元の写真なら EXIF の向きに従って回すので、利用者には「載せたら倒れた」と見える）。直し方は、展開の前に向きだけを読み（[exif.go](https://github.com/mtkhash/poc-sandbox/blob/day55/products/sns/api/internal/social/internal/adapter/imaging/exif.go)。JPEG の APP1・PNG の eXIf・WebP の EXIF から TIFF の 0x0112）、表示用に縮めた後で回す（14ms。サムネイルは表示用から縮めるので向きを引き継ぐ）。EXIF の読み取りは信頼できない入力の解析なので、ファズテスト（20 秒・250 万回）で範囲の外を読まないことを確かめた。

位置情報が残るのは、complete されずに隔離の置き場所に残った元の写真だけ（非公開、ライフサイクルで1日）。色の範囲（iPhone の Display P3 の ICC プロファイル）は Go が読まずに書き直すので、ICC も落ちる。今回は扱わず、SNS の改善案に足した。

## ステップ5: 投稿に結ぶ・使われていない画像を消す

`POST /posts` に省略できる `mediaIds`（4枚まで）を、投稿の応答に `media`（id・種類・表示用の寸法）を足した。結び付きは [013_post_media.sql](https://github.com/mtkhash/poc-sandbox/blob/day55/products/sns/db/migrations/013_post_media.sql) の `post_media`（`upload_id` は一意）。投稿・判定の記録・画像を1つのトランザクションで入れ、画像は uploads の行を `ready → attached` に書き換えてから結ぶ（[pg/post.go](https://github.com/mtkhash/poc-sandbox/blob/day55/products/sns/api/internal/social/internal/adapter/pg/post.go)）。同じ行を書き換えるので、同時に付けた2つ目は1つ目を待ち、もう ready でないので止まる。

| 試したこと | 予想 | 結果 |
|---|---|---|
| 自分の ready の画像2枚 | 201 | 201、付けた順に media 2枚、state attached |
| 他人の・pending の・ない id | 400（区別しない） | 400・400・400 |
| 付いている画像をもう一度 | 409 | 409 |
| 同じ画像を2つの投稿で同時に（10回） | 1つだけ通る | 10回とも 201 と 409、2つの投稿に付いた画像 0 |
| 5枚 | 400（仕様で止まる） | 400 `maximum number of items is 4` |
| v2 の互換の検査 | 通る | v1・v2 とも通る（項目と 409 を足すだけ） |
| v1 で読む・送る | v1 は変えない | 応答に media なし（版の変換で消す）、`mediaIds` は 400 |

使われていない画像は2通りある。complete したが投稿しなかった物と、投稿を消した物（`post_media` は CASCADE で消えるが、ストレージは DB から消せない）。前者は作ってから `UPLOAD_UNUSED_AFTER`（既定 24h）より古い pending・ready・rejected、後者は投稿を消す文で `deleting` にした物として、api が `UPLOAD_SWEEP_EVERY`（既定 1h）ごとに拾う（[media.go](https://github.com/mtkhash/poc-sandbox/blob/day55/products/sns/api/internal/social/internal/core/media/media.go) の `Sweep`）。順番は「行を deleting にする → ストレージ（隔離の元・display・thumb）を消す → 行を消す」。行を先に消すと、ストレージで失敗した物の記録がなくなり二度と消せない。拾う問い合わせは `FOR UPDATE SKIP LOCKED` なので、付けている途中の画像は飛ばし、api を何台並べても取り合わない。

5秒・2秒にして測った（[step5.py](step5.py)）。

| 試したこと | 予想 | 結果 |
|---|---|---|
| ① 投稿に付けなかった画像 | 消える | 表・sns-media・隔離のどれからも消えた |
| ② 投稿を消した直後 | ストレージに残り、次の回で消える | 次の回まで残る。2秒ごとなので、見に行く前に消えていた |
| 投稿に付いている画像（10秒以上たった後） | 残る | 残る（state attached、media 1枚） |
| ストレージを止めて②（`step5.py fail`） | — | 1回目は失敗して行は deleting のまま、戻すと次の回（2秒後）に消えた |
| ない物を S3 で消す | 成功（冪等） | 成功 |

1回に消す時間は、1枚（隔離・display・thumb の3つの削除）で 100〜400ms。消す物がない回はログを出さない。

## ステップ6: 見せ方（鍵アカウント）と画面

sns-media は公開にせず、Go が投稿を返す時に、表示用とサムネイルの**署名した GET の URL** を付ける（`media[].url`・`thumbUrl`）。見てよいかは、投稿を読む SQL（day25 からの見える範囲の決まり）が先に決めているので、見えない投稿の画像には URL が渡らない。バケツを誰でも読めるようにすると、鍵アカウントの画像も URL を知る人がいつまでも見られ、フォローを外しても止められない。

署名の時刻を1時間の区切りに丸め、期限は2時間にした（`MEDIA_URL_WINDOW`・`MEDIA_URL_TTL`）。区切りの中では同じ URL になり、ブラウザのキャッシュが効く。期限は「区切り + BFF の作り置き（[public.ts](https://github.com/mtkhash/poc-sandbox/blob/day55/products/sns/web/src/lib/public.ts)）の最長 3600 秒」。SDK の `PresignGetObject` は署名の時刻を今に固定するので、署名の部品 `v4.Signer` を直に使った（[s3.go](https://github.com/mtkhash/poc-sandbox/blob/day55/products/sns/api/internal/social/internal/adapter/s3/s3.go) の `PresignGet`）。キャッシュの長さは `response-cache-control=private, max-age=7200` を署名に入れて、ストレージの応答に付けさせる。

| 試したこと（[step6.py](step6.py)） | 予想 | 結果 |
|---|---|---|
| 承認された人が鍵アカウントの投稿の画像を読む | 200 | 200、`cache-control: private, max-age=7200` |
| 同じ区切りでもう一度読む | 同じ URL | 同じ URL |
| 承認されていない人が投稿を読む | 404（URL も渡らない） | 404 |
| 承認された人から URL をもらって読む | 期限までは見られる | 200 |
| 署名を外す・thumb の署名で display を読む | 403 | 403・403 |
| 期限 15 秒にして 20 秒後に読む | 403 | 403 |
| 期限 15 秒のまま、作り置きのある画面を 20 秒あけて2回 | 古い URL が出て 403 | 同じ URL が出て、画像は 403 |
| 署名の手間（20 件 × 4枚 = URL 160 個） | +3ms ほど | Go の中で +2.2ms（1つ 14µs）、JSON 0.14ms。外から測ると +5〜10ms |

外から測った差が大きいのは、応答が 4KB から 88KB になり（URL 1つ 435 文字で、70KB ほどが URL）、応答の検査・転送・読む側の解析が重くなるため。SQL（`json_agg` で画像を添える）は画像あり・なしで変わらなかった（どちらも 4〜6ms）。

画面（[forms.tsx](https://github.com/mtkhash/poc-sandbox/blob/day55/products/sns/web/src/components/forms.tsx) の `PostForm`、[PostList.tsx](https://github.com/mtkhash/poc-sandbox/blob/day55/products/sns/web/src/components/PostList.tsx)）は、ファイルをフォームから外し、1枚ずつ「BFF に署名を頼む → ブラウザがストレージへ直に PUT → BFF から complete」として、置き終えた画像の id だけを投稿の Server Action に渡す。Playwright（[ui/post.mjs](ui/post.mjs)）で JPEG（730KB、向き 6）と PNG を投稿した。

| 時刻 | 送り先 | 何を | 送ったバイト |
|---|---|---|---|
| 0ms | BFF（Server Action） | 署名を頼む | 21 |
| 265ms | ストレージ（9100） | PUT（CORS） | 本体 |
| 1855ms | BFF | complete | 40 |
| 1978〜2668ms | 2枚目 | 同じ | |
| 3002ms | BFF | 投稿（id 2つ） | 534 |

BFF に届いたのはどれも 534 バイト以下で、画像の本体は BFF も Go も通らない。縦の写真は 300×400 のサムネイルで正しい向きに出た。読み直すと同じ URL になり、CDP で見ると画像はストレージに行かずキャッシュから出た（`transferSize` は、別のオリジンの画像では `Timing-Allow-Origin` がないと常に 0 なので、キャッシュの証拠にならない）。

この時の complete は、4000×3000 の JPEG で 0.9〜1.2 秒かかった（展開 215〜347ms・回す 120〜259ms・縮めて書く 498〜820ms）。Mac の上で同じベンチマークを流すと 210ms で変わらず、コンテナの中だけが遅かった。ステップ7で Docker Desktop を起動し直すと 241ms（展開 68ms・回す 9ms・縮めて書く 147ms）に戻った。

## ステップ7: まとめ

その日だけの仕掛けを外した。

- 実験の口: `LAB_UPLOAD_PAUSE`・`LAB_UPLOAD_NO_IF_MATCH`（ステップ2の差し替え）、`UPLOAD_MAX_PIXELS=off`（ステップ3の爆弾）、ログ `storage read`
- ログ `image processed` の確保した量: `runtime.ReadMemStats` は Go の全体を一瞬止めるので、測る時だけの物。寸法・向き・時間は残した
- フォームの POST の署名: 画面は PUT しか使わないので外し、`POST /uploads` の応答は 1649 バイトから 706 バイトになった

外した後も、Go のテスト・型の検査・`check-compat.sh` は通り、[step5.py](step5.py) と画面からの投稿（[ui/post.mjs](ui/post.mjs)）は外す前と同じ結果だった。使われていない画像を消す処理・署名した GET の URL の期限は、既定の 24h・1h・2h で動かしている。

後片付け: 測るために短くした `UPLOAD_*`・`MEDIA_URL_*` は既定に戻した。試した利用者・投稿・画像（`day55*`）は手元の DB とストレージに残るが、投稿に付いていない画像は 24 時間で消える。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| presigned URL で、画像の本体が Go を通らずに置けるか | 置けた。Go を通るのは署名の発行（約 19µs、往復なし）と、確かめる時に読む分だけ。画面からでも BFF に届いたのは 534 バイト以下 |
| 署名で何が縛れるか | PUT は場所・種類・大きさちょうど、POST は大きさの範囲まで。中身は縛れず、HTML も image/jpeg として置けた |
| 中身で種類を確かめられるか | 先頭 512 バイトのマジックバイトで決めた。HTML は 422。ただし polyglot と壊れた WebP は通るので、決め手は書き直し |
| サムネイルを作れるか、重さは | 表示用 2048・サムネイル 400 を段にして 4000×3000 で 241〜259ms。CatmullRom を元から使うと 600ms・249MB |
| 小さなファイルでメモリを食いつぶせるか | 0.85MB の PNG が 902MiB に、3.4MB の PNG は api を OOMKilled にした。寸法を先に読む上限で 422 |
| EXIF（位置情報）を消せるか | 書き直すと全部落ちた。向きも落ちて縦の写真が倒れるので、向きだけ先に読んで焼き込んだ（14ms） |
| 確かめてから使うまでに差し替えられないか | 差し替えられた（HTML が公開された）。ETag を条件にすると 409、全体を1回読んで書き直すと元から起きない |
| 投稿に付けない画像・消した投稿の画像が残らないか | 行を deleting にしてからストレージ・行の順で消し、ストレージが止まっていた分も次の回で消えた |
| 鍵アカウントの画像を守れるか | 見える投稿にだけ署名した GET の URL を付けた。もらった URL は期限（2時間）までは使える |
