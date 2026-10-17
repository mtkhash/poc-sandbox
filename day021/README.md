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

- 1回目は**成功した**。supabase-js は中で `fetch` を使い、Next.js が前のビルドの応答を `.next/cache/fetch-cache/` に残していて、それを使った。ページの時刻は新しいのに、一覧は前の DB のまま（後で入れた投稿がない）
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

## 後片付け

（最後に書く）
