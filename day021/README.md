# day21: サーバーレス・エッジ＋BaaS（Next.js + Supabase）で掲示板

Webスタックの変遷の7つ目（2020年代）。day20 と同じ掲示板を、**Next.js（App Router）が DB を読んでページを作り、結果を覚えておき、投稿があった分だけ作り直す**形にする。DB と API は BaaS の Supabase（day13 の GRANT と RLS の続き）。最後に Vercel に載せる。基準線は day20（Jamstack: 全部をビルドで作り、API は別の場所）。

## ステータス

進行中（2026-10-17〜）

## 位置づけ

- Next.js（8089）→ Supabase のデータ API（54321。PostgREST）→ PostgreSQL（54322）
- Supabase は `npx supabase start`（CLI が Docker に API・DB・Studio などを立てる）。Next.js は Docker Compose の `app`（`next build` → `next start`）。どちらも手元だけ（`127.0.0.1`）

## 進め方

1=準備と一覧（Server Component と `'use cache'`）、2=投稿・削除（Server Actions と、削除キーの照合をどこに置くか）、3=キャッシュと作り直し（`updateTag`・ページ送り・件数）、4=エスケープ・XSS とキー・CSRF、5=Vercel ＋ Supabase（クラウド）、6=まとめ

## ステップ1: 準備と一覧

**Next.js 16.4**（`create-next-app` の既定で `cacheComponents: true`）・React 19.3・**supabase-js 2.118**・Supabase CLI 2.121（`npx supabase`、ホストに入れない）・PostgreSQL 17。`app/node_modules/` は 22 パッケージ・349MB（ほとんどが Next.js 本体）。

```sh
npx supabase start            # supabase/migrations/ と seed.sql を流す
docker compose up -d          # next build → next start
curl localhost:8089/
```

**Supabase の設定（[supabase/config.toml](supabase/config.toml)）**: `auto_expose_new_tables = false`（day13 と同じく、GRANT は自分で書く）。使わない Realtime・Storage・メール・Edge Functions・ログ分析は止めた。それでもコンテナは6つ（Studio 219MB・Kong 101MB・DB 85MB など）。

**DB（[supabase/migrations/20261017000000_posts.sql](supabase/migrations/20261017000000_posts.sql)）**: 検証は CHECK 制約（`char_length` は文字の数）。anon には `SELECT` を**列を指定して**（`delete_key_hash` を除く）だけ許し、RLS で全行を読めるようにした。publishable キーで curl すると:

| リクエスト | 結果 |
|---|---|
| `select=id,name,body` | 読める |
| 列を指定しない（`select=*`。既定） | **42501**（ハッシュ列の権限がない）。列は必ず書く |
| `select=delete_key_hash` | 42501 |
| `POST`・`DELETE` | 42501・401（GRANT がない）。行は残った |

**ページ（[app/app/page.js](app/app/page.js)・[app/lib/posts.js](app/lib/posts.js)）**: Server Component が supabase-js で20件を読む。読む関数に `'use cache'`・`cacheLife('max')`・`cacheTag('posts')` を付けた。キーは `NEXT_PUBLIC_` を付けない環境変数で渡し、`import 'server-only'` でブラウザ向けのコードから読めないようにした。

`next build` が `/` を **Static**（ビルドの時に DB を読んで作る。作り直しは30日・期限1年）にした。day20 と同じく、ビルドの後に DB へ直接入れた投稿は `/` に出ない（ステップ2・3で投稿の時に捨てる）。

| | day20（Astro） | day21（Next.js） |
|---|---|---|
| 最初の HTML | 5.0KB。投稿20件 | 17.0KB。投稿20件が**2回**入る（HTML と、RSC のデータ `self.__next_f` 11.6KB） |
| JS | 0本 | **6本・570KB（gzip 175KB）**。自分で書いたブラウザ向けの JS は0なのに、ルーターと React 本体が付く |
| 応答（200回の中央値） | 1.8ms（nginx） | 11ms（`next start`。`x-nextjs-cache: HIT`） |
| 見る時に動くもの | nginx 7.6MB | Node 122MB |

`/_next/static/` の JS は `max-age=31536000, immutable`、HTML は `s-maxage=2592000, stale-while-revalidate`（CDN 向け。day20 の Pages では `_headers` を自分で書いた）。

**ビルドの時に Supabase が止まっていたら**:

- 1回目は**成功した**。supabase-js は中で `fetch` を使い、Next.js が前のビルドの応答を `.next/cache/fetch-cache/` に残していて、それを使った。ページの時刻は新しいのに、一覧は前の DB のまま（後で入れた投稿がない）。ステップ3で `no-store` にした
- `fetch-cache` を消すと、`posts: TypeError: fetch failed` でビルドが止まり、`.next` が作りかけになって **`next start` も起動しなかった**（day20 のステップ1と同じ形。Vercel ではデプロイごとに置き場所が分かれる。ステップ5）

## ステップ2: 投稿・削除

**流れ**: フォーム → Server Action（[app/app/actions.js](app/app/actions.js)。day19 と同じ検証）→ DB の関数 `create_post`・`delete_post`（[supabase/migrations/20261017000100_post_functions.sql](supabase/migrations/20261017000100_post_functions.sql)）→ `updateTag('posts')` で一覧の作り置きを捨てる。

- 関数は `security definer`（持ち主の postgres の権限で動く）・`search_path = ''`。削除キーは pgcrypto の bcrypt（cost 10。既定の 6 は 7ms、10 は 64ms）。照合も DB の中（`crypt(キー, ハッシュ) = ハッシュ`）で、ハッシュは DB の外に出ない
- 画面: 投稿フォームは `useActionState`、削除は prompt ＋ `useTransition`（[app/components/](app/components/)）

**DB の関数で見つけた落とし穴**:

| | 起きたこと | 直し方 |
|---|---|---|
| 関数の既定の権限 | **PUBLIC（全員）が実行できた**。`auto_expose_new_tables = false` はテーブルにしか効かない | `revoke execute … from public` を書く |
| テーブルの既定の権限 | 自動公開をオフにしても anon などに TRUNCATE・REFERENCES・TRIGGER・MAINTAIN が付いた（day13 と同じ） | `revoke` |
| 制約違反のエラー | 本文が長すぎると、23514 の `details` に**行がまるごと**載り、削除キーのハッシュ（`$2a$06$…`）が返った。PostgREST は DB のエラーをそのまま返す。anon として直接 INSERT した時は `details` が出ない（RLS が効く役割には行を見せない）。`security definer` の中は postgres として動くので、全部の列が出た | 関数の中で、INSERT の前に長さを確かめる（`"message":"body"` だけになった） |
| anon に関数を許した時 | Next.js を通らずに `/rest/v1/rpc/create_post` を直接呼べ、DB には入るが `updateTag` が呼ばれず、一覧は `HIT` のまま出なかった | 関数を呼べるのを service_role（Next.js が持つ secret キー）だけにした |

**secret キーでできること**: service_role は RLS を飛ばせる（`rolbypassrls`）が、GRANT は飛ばせない。自動公開をオフにしたので、テーブルの権限は何もない。secret キーで posts を読むと 42501、全部を消そうとしても 403。**この2つの関数を呼ぶことしかできない**（クラウドの既定の自動公開オンなら、全部の表を読み書きできる鍵になる）。ブラウザに配る JS・HTML にキーは入っていない。

| キー | 持つ場所 | DB での役割 | できること |
|---|---|---|---|
| publishable | Next.js のサーバー | anon | posts の4列を読む |
| secret | Next.js のサーバー | service_role | `create_post`・`delete_post` を呼ぶ |

**ブラウザで確かめた**（Playwright 1.64 の Chromium）:

- JS あり: 投稿は `POST /`（`Next-Action` ヘッダーに関数の ID、本文は multipart）1回。応答（`text/x-component` 2.8KB、`x-action-revalidated: 1`）に**作り直した一覧が入っていて**、0.1〜0.2秒で画面に出た（起動直後の1回目は 1.4秒）。別の人が開くと `x-nextjs-cache: MISS`（作り直し）で出る
- 削除: 違うキーは alert、正しいキーで消え、別の人にも消えている
- JS なし: フォームが普通の POST で送られ、Next.js がページごと作り直して返す。エラーも出る（day19 の SPA は JS がないと何もできなかった）

## ステップ3: キャッシュと作り直し

### ページ送りと名札

古いページは `/older/<id>`（その id より古い20件。キーセット）。[app/lib/posts.js](app/lib/posts.js) の `getPosts(before)` は引数ごとに別の作り置きになり、名札を3種類付ける。

| 名札 | 付くページ | 捨てる時 |
|---|---|---|
| `posts:latest` | `/` | 投稿（Server Action の `updateTag`） |
| `post:<id>` | その投稿が載っているページ | 削除（同上） |
| `posts` | 全ページ | DB からまとめて変わったと知らされた時 |

**[app/app/older/[id]/page.js](app/app/older/[id]/page.js) の書き方**: `params` を `<Suspense>` の外で待つとビルドが止まった（Partial Prefetching が有効だと、外枠（App Shell）をビルドの時に作れない）。中に入れると、初めての URL は毎回「外枠＋流し込み」（`no-store`）になり、作り置きにならなかった。`generateStaticParams` を書くと格上げされた。ただし空の配列はビルドエラー（1件以上が要る）なので、最新ページの次の1件を返す。

| `/older/27` | 応答 | 中身 |
|---|---|---|
| 1回目 | 0.18秒（最初のバイト 0.03秒）・`private, no-store` | 外枠＋流し込み。裏で作り置きを作る |
| 2回目から | 0.02秒・`HIT` | 完成したページ |

**作り直される範囲**:

- 投稿: `/` だけが `MISS`。古いページは前の作り置きのまま（day20 は番号で切ったので、1件で全ページが変わった）
- 削除（id 20）: 載っていた `/older/28`・`/older/27` だけ作り直し、載っていない `/`・`/older/8` は `HIT`
- ただし、**ビルドの時に作ったページ**（`/older/28`）は、捨てた直後の1回目に**ビルドの時の HTML** を返した（その間に作り直した版よりも古い。消した投稿が1回だけ戻る）。2回目からは新しい。開かれてから作ったページは、すぐ新しくなった

### 件数（10万件）

DB に直接10万件を入れた。

| | day20（Astro） | day21（Next.js） |
|---|---|---|
| ビルド | 35.8秒・5000ページ | **6秒**（ページを作るのは 0.9秒）・2ページ（`/` と `generateStaticParams` の1つ） |
| 奥のページ | 作り置き済み | 1回目 30〜55ms、2回目から 3ms |
| DB | — | `id < X order by id desc limit 21` は主キーの索引を逆にたどり 1ms |

**作り置きは開かれた URL の数だけ増える**: `/older/<数字>` はどの数字でもページになる。異なる5000・1万の id を開くと:

| | 前 | 5000ページ | 1万ページ |
|---|---|---|---|
| Node の RSS | 84MB | 864MB | 1220MB |
| ディスク（`.next/server/route-cache/`） | — | 274MB | 548MB |

1ページ約55KB をディスクに書いた。URL を変えて叩き続けると、サーバーのメモリとディスクを外から増やせる。

### 2台にした時

同じビルド・同じ `.next` のフォルダで、2台目の `next start`（8090）を立てた。8089 で投稿すると、8089 は `MISS` で出たが、**8090 は15秒後も `HIT` で古いまま**。どの名札を捨てたかは各プロセスのメモリにしかない。8090 を再起動すると、8089 がディスクに書いた新しいページを読んだ。複数台では、共有の置き場所（cache handler）が要る（Vercel はステップ5で見る）。

### DB の変更を Next.js に知らせる

ステップ2の「Next.js を通らない書き込みに気づけない」の対策として、Supabase の Database Webhooks と同じ仕組みを書いた（[supabase/migrations/20261017000200_revalidate_webhook.sql](supabase/migrations/20261017000200_revalidate_webhook.sql)・[app/app/api/revalidate/route.js](app/app/api/revalidate/route.js)）。

- posts の INSERT・UPDATE・DELETE の**文ごと**のトリガーが、変わった id を pg_net（DB から HTTP を送る。COMMIT の後に裏の worker が送る）で `/api/revalidate` に1回送る。行ごとのトリガーだと、10万件の INSERT で10万回送ることになる。100件を超えたら id を並べず、`posts` を捨てる
- 送り先と合言葉は `private.settings`（データ API に出していないスキーマ）。値は `seed.sql` で入れる
- 受け口は合言葉を `timingSafeEqual` で比べる（なしは 403）。Route Handler では `updateTag` が使えないので `revalidateTag(tag, { expire: 0 })`

SQL で直接 INSERT すると `/` が `MISS` で作り直され、UPDATE すると載っていたページが作り直された（`net._http_response` は 200）。Server Action を通った書き込みは、`updateTag` とこの知らせで2回捨てる。

### ビルドが13分前の応答でページを作った

DB を作り直した（45件）直後のビルドで、`/` の先頭が**もう DB にない** `post-47` になった。`.next/cache/fetch-cache/` に、14:22 に保存した最新ページの応答（先頭 47・45、`revalidate: 900`）が残り、14:35 のビルドがそれを使っていた。ステップ1の「Supabase が止まっていてもビルドが通った」と同じ原因。supabase-js の fetch を `cache: 'no-store'` にした（[app/lib/supabase.js](app/lib/supabase.js)。作り置きは `'use cache'` で管理する）。fetch-cache はできなくなり、Supabase を止めると `fetch failed` で素直に失敗した。

## ステップ4: エスケープ・XSS とキー・CSRF

### XSS

`<img src=x onerror="alert(1)">`・`</script><img src=x onerror=alert(2)>`・`<script>alert(3)</script>` を投稿し、Chromium で `/` を開き、ページ送りして戻った時も含めて alert を数えた。

| 書き方 | HTML の中 | RSC のデータ（`self.__next_f`）の中 | alert |
|---|---|---|---|
| `<p>{p.body}</p>`（いまの書き方） | `&lt;img …` | `<` を `<` にする。`</script>` で抜けない | なし |
| `dangerouslySetInnerHTML`（一時的に変えた） | `<img …>`・`<script>` がそのまま | 同上 | **3つとも出た** |

`<script>alert(3)</script>` も動いた。サーバーで作った HTML に `<script>` 要素として書かれ、読み込みの時に実行された（後から `innerHTML` で入れた `<script>` は動かない。day19 の SPA ではこれは出ない形）。day20 の JSON の `<script>` 埋め込みは `</script>` で抜けたが、RSC のデータは抜けなかった。

**消した後の残り方**: SQL で消すと、トリガーの知らせで `/` からはすぐ消えた。ビルドの時の `server/app/index.html` と `route-cache` の `.rsc` には残る。ビルドし直さずに `next start` をやり直しても、返したのは作り直した後の版（消えている）。残ったファイルが返るのは、ステップ3の「ビルドで作ったページを捨てた直後の1回」。

### CSRF

Server Action に、隠し項目をそろえた POST を Origin を変えて送った。

| Origin | 応答 | 投稿 |
|---|---|---|
| 同じ | 200 | 入った |
| `http://evil.example` | **500**（ログ: `x-forwarded-host` と `origin` が一致しないので中止） | 入らない |
| `null` | 500 | 入らない |
| なし（curl） | 200（ログに警告だけ） | **入った** |

ブラウザは別のサイトからの POST に Origin を付けるので、CSRF は塞がる。別のサイト（`evil.example`）のページから自動送信するフォームを Chromium で開くと、`Origin: http://evil.example` で 500、投稿は0件。Origin を付けない curl は通る（ブラウザ以外は、もともと誰でも直接叩ける前提で、Server Action の中で検証する）。拒否が 403 ではなく 500 なので、エラーの監視には「攻撃」と「壊れた」が混ざる。

### キーがブラウザに出るか

一時的に書き換えて、`next build` の出力（`.next/static/`。ブラウザに配る JS）を見た。

| 書き方 | 結果 |
|---|---|
| Client Component から `lib/supabase.js`（`import 'server-only'`）を import | **ビルドが止まった**（`You're importing a module that depends on "server-only"`） |
| Client Component で `process.env.NEXT_PUBLIC_DEMO_KEY` | **値が文字のまま JS に埋め込まれた**（ビルドの時に置き換える。後から環境変数を変えても JS は変わらない） |
| Client Component で `process.env.SUPABASE_SECRET_KEY` | `env.SUPABASE_SECRET_KEY` の参照のまま。ブラウザでは undefined。値は入らない |

secret キーに `NEXT_PUBLIC_` を付けると、ブラウザに配る JS に入る。day13 では、ブラウザに配るのは publishable キーだけだった（守りは RLS）。ここではどちらもサーバーだけに置き、`server-only` で import の間違いをビルドで止める。

## ステップ5: Vercel ＋ Supabase（クラウド）

Supabase のプロジェクトは day13 の「101projects」と分け、`day21-bbs`（Tokyo）を作った。secret キーはプロジェクトに1つなので、同居させると非公開のトラッカーの鍵まで Vercel に置くことになる。作成画面の Security は day13 と同じ（Data API オン・自動公開オフ・自動 RLS オン）。Vercel は Hobby（無料）・Git とはつながず、CLI（**vercel 64.5**）でデプロイした。

```sh
npx supabase link --project-ref <ref> && npx supabase db push   # マイグレーションの3つだけ。seed.sql は流さない
cd app && npx vercel@latest link && npx vercel@latest deploy --prod
```

- キーは gitignore した `day021/.env.cloud` に書き、Vercel には画面で4つを **Secret**・Production だけに入れた（`NEXT_PUBLIC_` は付けない）。通知先と合言葉（`openssl rand -hex 32`）は SQL Editor で `private.settings` に入れた
- `vercel link` は、使わない `VERCEL_OIDC_TOKEN` を `app/.env.local` に書いた（消した）。`vercel deploy` が `.env*` を送らないよう [app/.vercelignore](app/.vercelignore) を足した
- Vercel のビルドでは Next.js の使用状況の送信が有効だったので、`NEXT_TELEMETRY_DISABLED=1` を入れた

**クラウドの DB の権限**: ステップ1・2の curl と同じ結果（anon は4列だけ・`select=*` は 42501・関数は secret キーだけ・secret キーでも表は読めない・長すぎる本文は `"message":"body"` だけ・`private` は API に出ない）。

**関数のリージョン**: 既定は米国東部（iad1）。DB は東京なので、[app/vercel.json](app/vercel.json) で `hnd1` にした。`x-vercel-id` は「受けた CDN::関数::…」の順。

| | iad1（`hnd1::iad1::`） | hnd1（`hnd1::hnd1::`） |
|---|---|---|
| 投稿（Server Action） | 1.58〜1.66秒 | **0.21〜0.37秒** |
| 初めての `/older`（全体） | 0.63〜1.61秒 | 0.19〜0.37秒（デプロイ直後の1回目は 1.40秒） |
| 作り置きの `/`・`/older` | 0.04〜0.07秒（`HIT`） | 同じ |

1回の投稿で関数は DB と何回かやり取りするので、太平洋の往復がその回数分乗る。

**作り置きの共有**: 手元の2台構成（ステップ3）と違い、全部の台で同じ作り置きを使う。投稿の1秒後に30本を同時に GET すると、新しい版は1本（`REVALIDATED`）だけで29本は古い版（`STALE`）。2秒後には30本とも新しい版の `HIT`（2回試して同じ）。作り直しの最中に来たリクエストには古い版を返す。関数が iad1 の時に1回だけ、作り直した新しい版の直後に古い版（`STALE`）が2回返った。hnd1 で同じ条件を2回試した時は起きなかった。

**DB からの知らせ**: secret キーで `create_post` を直接呼ぶ（Next.js を通らない）と、トリガー → pg_net → `/api/revalidate` で、約2秒後に `/` が `REVALIDATED` で作り直されて出た（直後の1回は pg_net が送る前で `HIT` の古い版）。

**ブラウザへの Cache-Control**: `public, max-age=0, must-revalidate`（手元の `next start` は `s-maxage=2592000, stale-while-revalidate`。Vercel は作り置きを自分の CDN で持ち、ブラウザには毎回確かめさせる）。

**ビルドの失敗**: ビルドの時だけ `SUPABASE_URL` を壊して（`--build-env`）デプロイすると、`posts: TypeError: fetch failed` で失敗した。失敗したデプロイは `● Error` で残るだけで、本番は前の版を返し続けた（手元のステップ1では `.next` が作りかけになり起動しなかった。day20 は `releases/` に作って付け替えるのを自分で書いた）。

**デプロイごとの URL**: `day21-<id>-….vercel.app` は Vercel のログインへ 302（Deployment Protection の既定）。day20 の Cloudflare Pages は、古いデプロイの URL も誰でも見られた。

**`/older/<数字>` を3000通り開いた**: 10本ずつ同時に、64秒。どれも2回目からは `HIT`（0.06〜0.07秒）。手元ではこれで Node のメモリとディスクが増えたが、Vercel では作り置きは Vercel の置き場所に入り、使用量（ISR の書き込み）として数えられる。`vercel usage`・`vercel metrics` は Hobby では使えない（請求のデータがない・`payment_required`）。

## 後片付け

（最後に書く）
