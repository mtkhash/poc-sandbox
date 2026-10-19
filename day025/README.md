# day25: Go の API ＋ Next.js の BFF で SNS（主軸の構成を初めて組む）

day22 で決めた主軸の構成（ブラウザ → Next.js の BFF → Go の API → PostgreSQL）を、初めて端から端まで組む。題材は掲示板をやめ、フォロー・鍵アカウント・いいね・タイムラインのある SNS にした。人によって見える投稿が違い、1画面に複数のデータを集めるので、BFF の論点（約束の型・2段の認証・集約・作り置き・エラーの伝え方・権限の置き場所）が出やすい。

## ステータス

完了（2026-10-18）

## 位置づけ

- Next.js 16.4（8100）→ Go 1.27 の API（8101）→ PostgreSQL 18（5436）。Docker Compose で手元だけ（`127.0.0.1`）。Next.js は開発中はホストの `npm run dev`、確かめる時は `docker compose --profile web up -d --build`（standalone の出力）
- 仕様が先（[openapi.yaml](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/openapi.yaml)）。Go は day23 の作り（oapi-codegen の strict server・kin-openapi の検証・Problem Details・JWT とリフレッシュトークン）を流用し、Cookie のセッションと GitHub のログインは外した（ブラウザとの Cookie は BFF が持つ）

## 進め方

1=仕様と Go の API、2=Next.js の BFF（型の生成・ログイン・画面）、3=2段の認証を詰める、4=集約をどこでやるか、5=作り置きと消し方、6=エラーの伝え方、7=まとめ

## ステップ1: 仕様と Go の API

```sh
docker compose up -d --build db api
```

**表（[db/migrations/001_init.sql](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/db/migrations/001_init.sql)）**: `users`（`is_private` = 鍵アカウント）・`follows`（`pending` か `accepted`）・`posts`・`likes`（主キー `(post_id, user_id)` で1人1回）・`refresh_tokens`。

**見える範囲の決まりは1か所**（[api/store.go](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/api/store.go) の `canSeeSQL`）: 「鍵がない・本人・承認済みのフォロワー」のどれか。タイムライン・その人の投稿・投稿1つ・いいねが同じ SQL の断片を使う。ログインしていない時は見ている人を `NULL` で渡し、比べた結果が `NULL`（偽）になるので鍵アカウントは見えない。JWT にはid と名前だけを入れ、権限に関わる値は入れない（day23 のステップ3で、役割を入れると外しても期限まで残った）。

| 試したこと（bob が鍵アカウント） | 結果 |
|---|---|
| carol → alice・bob をフォロー | `accepted`・`pending` |
| ログインなしで bob のプロフィール | 200。名前・数・`isPrivate: true`・`canSeePosts: false`（鍵でもプロフィールは見える） |
| 承認前の carol が bob の投稿の一覧 | **403**（鍵があることはプロフィールで分かるので隠さない） |
| 承認前の carol が bob の投稿を id で読む・いいね | **404**（id は転送などで手に入るので、あることも教えない） |
| 承認前の carol のタイムライン | alice の投稿だけ |
| bob が承認 → 一覧・id・タイムライン | 200・200・bob の投稿が入る |
| 同じ投稿に2回いいね | 204・204、`likeCount: 1` |
| 他人の投稿を消す | 403 |
| bob が鍵を外す | 承認待ちを同じトランザクションで全部承認。ログインなしで投稿が 200 |

**「なくてもよい」ログインと、正しくないトークン**: プロフィールと投稿の読み取りは、ログインしていなくても読め、していれば自分との関係（フォローの状態・自分がいいねしたか）も返す。仕様では `security: [{}, {bearerJWT: []}]` と書く。最初は**でたらめなトークンを付けても 200** で、ログインしていない人として返った。kin-openapi が `{}` の側で通すため。BFF から見ると、期限の切れたトークンで黙って「ログインしていない」画面（いいねの印が消える）が返り、更新すべきだと気づけない。`Authorization` が付いていて正しくなければ、`identify` で 401（`WWW-Authenticate: Bearer error="invalid_token"`）を返すようにした。付いていなければ今までどおり 200。

**ページ送りはカーソル**（前のページの最後の投稿の id より古いもの）。UUIDv7 は時刻順なので、id で並べれば新しい順になる。alice の投稿を2件ずつ読み、1ページ目の後に1件投稿すると:

| | 2ページ目 |
|---|---|
| カーソル（`id < 前のページの最後`） | 連投 3・連投 2（重ならない） |
| 番号（`OFFSET 2`） | **連投 4**・連投 3（1ページ目の最後がもう一度出る） |

タイムラインは上に投稿が増え続けるので、番号で送ると重なる（消えると飛ぶ）。カーソルの読み方は `posts (author_id, id DESC)` の索引だけで済んだ（Index Only Scan）。`limit+1` 件読み、余りがあれば次のページがあるとみなす。

## ステップ2: Next.js の BFF

```
ブラウザ ──Cookie（sid）──▶ Next.js ──Bearer JWT──▶ Go ──▶ sns（Go の表）
                              └──▶ bff（BFF のセッションの表）
```

**ログインの状態の置き場所**: Go から受け取ったトークンの組（アクセス5分・リフレッシュ7日）は、ブラウザに渡さず BFF の表（[db/migrations/002_bff.sql](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/db/migrations/002_bff.sql) の `bff_sessions`）に置き、ブラウザには32バイトのランダムな値の Cookie `sid` だけを渡す（[web/src/lib/session.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/lib/session.ts)）。表は Go と同じ PostgreSQL の別の DB（`bff`）・別のユーザーにし、`bff` のユーザーは Go の DB（`sns`）に接続できない（`User does not have CONNECT privilege`）。BFF が Go の表を直接読むと、Go に置いた見える範囲の決まりを通らない道ができるため。アクセストークンの期限が30秒を切っていたら、セッションを読む時に Go でリフレッシュして書き戻す。セッションは React の `cache` で1リクエストに1回だけ読む（レイアウトとページの両方から呼ぶので、そのままだと2回読み、2回リフレッシュしうる）。

**型**: openapi-typescript で [openapi.yaml](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/openapi.yaml) から [web/src/lib/api/schema.d.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/lib/api/schema.d.ts)（919行）を作り、openapi-fetch で呼ぶ（パス・パラメーター・本文・応答の形が型で決まる）。openapi-typescript 7.13 は peer に TypeScript 5 を要求し、TypeScript 7（Go で書き直され、型の出力に使う JS の API がない）と `npm install` で衝突した（`overrides` でも解けない）。依存に入れず、`npx -p openapi-typescript@7.13.0 -p typescript@5.9.3` で生成の時だけ呼ぶ。作られるのは型だけで、Go の側のように文字数や `pattern` を実行時に確かめるコードはない。

**画面**: タイムライン（`/`）・プロフィール（`/u/[name]`）・承認待ち・設定・ログイン・登録。書き込みは全部 Server Actions（[web/src/app/actions.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/app/actions.ts)）で、いいね・フォローは `<form action>` なので JS なしでも動く。作り置きはまだないので、Server Action の後は `revalidatePath` ではなく `refresh()`（今のページを描き直すだけ）。全ページが ƒ（Cookie を読むので、リクエストごとに描く）。プロフィールと投稿の一覧は互いに依存しないので、`Promise.all` で Go に同時に頼む。

Playwright（[e2e/step2.mjs](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/e2e/step2.mjs)）で、開発サーバーと本番のビルドの両方で同じ結果:

| 確かめたこと | 結果 |
|---|---|
| ログインせずに `/` | `/login` へ |
| bob を鍵に → carol がフォロー | 「承認待ち」、プロフィールに「🔒 鍵アカウントです…」（Go の 403 の `detail`） |
| bob が承認 → carol のタイムライン | bob の投稿が入る。いいねで `♥ 1`・`aria-pressed=true` |
| `<img src=x onerror=…>` の投稿 | 文字のまま表示（ダイアログは出ない） |
| ブラウザの Cookie | `sid` だけ（43文字・HttpOnly・Secure・SameSite=Lax） |
| ページの HTML・ブラウザ用の JS（612KB） | JWT（`eyJ`）・Go の場所（8101・`api:8080`）は含まれない |
| ブラウザが話した相手 | `localhost:8100` だけ |
| ログアウト | Go のリフレッシュトークンを revoke、BFF の行と Cookie を消す → `/` は `/login` へ |
| 空白だけの投稿 | kin-openapi の英語 `string doesn't match the regular expression "\S"` がそのまま画面に出た（ステップ6） |

Cookie は `Secure` なので、`http` で受け取れるのは localhost だけ。Playwright のコンテナから `http://host.docker.internal:8100` で開くと Cookie が付かないので、スクリプトの中に TCP の中継を置き、`localhost:8100` として開いた。

**約束（型）がずれた時**: 仕様の `likeCount` を `likesCount` に変えて試した。

| | 気づける所 |
|---|---|
| 両方を生成し直す | TS は `tsc`（`Property 'likeCount' does not exist … Did you mean 'likesCount'?`）、Go はビルド（`p.LikeCount undefined`） |
| **Go だけ生成し直し、TS を忘れる** | **どこも止まらない**。`tsc` は古い型どうしで通り、画面のいいねが `♥ ` と空になった（JSON にない `likeCount` が `undefined`） |

2つの言語で1つの仕様を使うと、生成のし忘れは型でも捕まらない。[check-generated.sh](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/check-generated.sh)（両方を生成し直し、`git diff --exit-code` で差があれば失敗）を CI に置く形にした。

## ステップ3: 2段の認証を詰める

**リフレッシュの同時実行**（[e2e/step3-race.sh](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/e2e/step3-race.sh)。`ACCESS_TTL=35s` にし、発行の6秒後に同じ `sid` で `/` を同時に開く）:

| 同時に | 直す前 | BFF の行を `FOR UPDATE` でロックした後 |
|---|---|---|
| 1本 | 200 | 200 |
| 2本 | 200 と **`/login` へ**。BFF の行が消え、Go の鎖は2本とも止められた | 200・200 |
| 5本 | 200 が1本、`/login` が4本 | 5本とも 200 |
| 20本 | — | 20本とも 200、Go への更新は1回（鎖は2本・使用済み1・止めた0） |

同じリフレッシュトークンを2本が Go に出し、2本目が day23 の「使い回し」の検出に当たって、本人がログアウトされた。ブラウザのタブを2つ開いている・ページと Server Action が重なる、で普通に起きる。待たされた側は、ロックが空いた後に読み直し、先の更新が済んでいればその組を使う（[web/src/lib/session-db.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/lib/session-db.ts) の `refresh`）。ロックは DB にあるので、Next.js を何台に増やしても効く。Go への HTTP の間、DB のトランザクションと接続を1つ握る。

**CSRF**: Server Action のフォームの HTML には、操作の ID と `bind` で渡した値が平文で入る（いいねなら `["<投稿の id>", true]`）。同じ形を curl で送った:

| Origin | 結果 |
|---|---|
| `http://evil.example` | **500**（`Invalid Server Actions request`。Origin と Host が違う）、いいねは増えない |
| なし | 200、いいねが増えた |
| `http://localhost:8100`（同じ） | 200 |

ブラウザは別のオリジンへの POST に必ず Origin を付けるので、Origin なしはブラウザ以外からで、その時に Cookie を持っているのは本人か、すでに盗んだ人。`SameSite=Lax` で別のサイトからの POST には Cookie も付かない。止めた時の状態コードは 403 ではなく 500。`bind` の値は書き換えられるので、見えるか・持ち主かは Go が確かめる（ステップ1）。

**置き場所の比較**: トークンの組を暗号化（AES-256-GCM）して Cookie に入れる方式を足し、`BFF_SESSION_STORE=cookie` で切り替えられるようにした（[web/src/lib/session-cookie.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/lib/session-cookie.ts)）。Server Component からは Cookie を書けないので、期限が近い時の更新は [web/src/proxy.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/proxy.ts)（Next.js 16 で middleware から改名）が描画の前に行い、新しい Cookie を応答とリクエストの両方に書く。`ACCESS_TTL=40s` で [e2e/step3.mjs](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/e2e/step3.mjs) を両方で流した:

| | BFF の表（`db`） | 暗号化した Cookie（`cookie`） |
|---|---|---|
| Cookie | `sid` 43文字 | `bff` **502文字**（毎回のリクエストで送る） |
| ログアウトした後に、写した Cookie で開く | 0秒後から `/login` へ（行を消すので） | **0秒後は 200**（ログインしたまま）。12秒後、更新が走って初めて `/login` へ |
| 期限の近い Cookie で同時に5本 | 5本とも 200（ロックで更新1回） | 200 が1本（新しい値）、4本は Cookie を**消す**応答。鎖は2本とも止められ、新しい値も次の更新で `/login` へ |
| BFF が持つもの | 表（DB） | 暗号化の鍵だけ |

**表のトークンの暗号化**: 表には `sid` の SHA-256 だけを置いたが、トークンの組は平文だった。BFF は Go へそのまま送るので一方通行のハッシュにはできず、表が漏れるとリフレッシュトークン（7日）でなりすませる。AES-256-GCM で暗号化して `access_token_enc`・`refresh_token_enc`（bytea）に置き、鍵は DB の外（環境変数 `BFF_TOKEN_KEY`）に置いた。行の `sid_hash` を追加データ（AAD）にして、暗号文をその行にひも付けた。アクセストークンは 259文字 → 287バイト（IV 12 ＋ 認証タグ 16）。

| 試したこと | 結果 |
|---|---|
| 表に平文の JWT（`eyJ`）が残るか | 0行 |
| DB に書き込める人が、carol の暗号文を alice の行に写す | alice の `sid` で `/login` へ（復号できず、ログインしていない扱い）。carol にはなれない |
| 鍵を替えて web を起動し直す | `/login` へ。鍵を戻すと 200 |
| 同時の更新（2本・20本） | 全部 200（暗号化の前と同じ） |

確認の行を作るスクリプト（[e2e/make-session.mjs](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/e2e/make-session.mjs)）の出力を zsh の `echo` で渡すと、`\x90` のような並びを1バイトとして解釈して SQL の bytea が壊れた（入った値の先頭が文字化けの印 `efbfbd`）。`printf '%s'` で渡す。

Cookie の方式は DB が要らない代わりに、ログアウトしても写しがアクセストークンの期限（5分なら4分30秒）まで使え、同時の更新を1本に絞る場所がない（ブラウザは最後に届いた `Set-Cookie` を残すので、どれが残るかで結果が変わる）。Go の側で「使った直後の数秒は使い回しとみなさない」猶予を置けば和らぐが、盗まれた時の検出が甘くなる。表の方式を既定にした。

## ステップ4: 集約をどこでやるか

タイムラインの1件には、投稿・書いた人・いいねの数・自分がいいねしたか、が要る。今の `/timeline` は Go が SQL の JOIN でまとめて返す。比べるため、Go に部品ごとの API（`/parts/timeline`・`/parts/users`・`/parts/likes`。1つずつと、`ids` でまとめての両方）を足し、BFF が組み立てる形を [web/src/app/lab/timeline/route.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/app/lab/timeline/route.ts)（`LAB=1` の時だけ開く）で測った。往復の遅れは、Go の入口でわざと待たせて再現した（`LAB_DELAY`。[api/parts.go](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/api/parts.go) の `labFaults`）。10人が3件ずつ投稿し、carol が全員をフォローした状態で、20件（書いた人7人）を各20回組み立てた中央値（[e2e/step4-seed.sh](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/e2e/step4-seed.sh)・[e2e/step4-measure.sh](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/e2e/step4-measure.sh)）:

| 往復の遅れ | JOIN（Go を1回） | 1件ずつ順に（41回） | 全部を同時に（41回） | 同じ人は1回（28回） | まとめて聞く（3回、2段） |
|---|---|---|---|---|---|
| 0 | 2.2ms | 56.8ms | 12.2ms | 9.7ms | 4.2ms |
| 5ms | 7.8ms | 381ms | 20.1ms | 18.0ms | 13.3ms |
| 30ms | 33.8ms | **1539ms** | 83.6ms | 83.2ms | 72.6ms |

- 時間は「往復の段の数 × 遅れ」でほぼ決まった。JOIN は1段、同時やまとめては2段（投稿 → 人といいね）、順に聞くと41段
- 同時に41回とまとめて3回は、遅れが大きいと段の数が同じなので差が縮む。遅れ0では 12.2ms と 4.2ms で、回数の多さがそのまま Go と BFF の手間になる
- **まとめて聞く形は、最初は書いた人が1人分・いいねが0件で失敗した**。仕様の `ids` は `explode: false`（`ids=a,b`）だが、openapi-fetch は既定で `ids=a&ids=b` と繰り返して送り、Go が 400（`parameter 'ids' is not exploded, but is specified multiple times`）を返していた。生成した型は `string[]` という形しか持たず、URL への並べ方（`style`・`explode`）は型に入らない。`querySerializer` で `explode: false` を指定した（[web/src/lib/api/client.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/lib/api/client.ts)）

**一部が落ちた時**（`LAB_FAIL_PATH` で 503 にした）:

| 落ちた所 | JOIN | まとめて聞く |
|---|---|---|
| いいねの部品（`/parts/likes`） | 影響なし | 20件・書いた人7人は出て、いいねだけ欠ける |
| まとめて返す `/timeline` | 0件（画面全体が出せない） | 影響なし |

今は部品も同じ Go・同じ DB なので、片方だけが落ちるのは作った状況。部品が別のサービス・別の DB に分かれた時に、BFF で組み立てる形が「一部だけ欠けた画面」を出せる。

**一部が遅い時の見せ方**: プロフィールの画面は、プロフィールと投稿の一覧を `Promise.all` で両方待ってから HTML を返していた。`LAB_SLOW_PATH=/users/alice/posts LAB_SLOW=2s` で一覧だけを2秒遅くし、一覧を `<Suspense>` で囲んで先にプロフィールを送る形に変えた（[web/src/app/u/[name]/page.tsx](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/app/u/[name]/page.tsx)）:

| | 最初の1バイト | 全部 |
|---|---|---|
| `Promise.all` | 2.04〜2.12秒 | 同じ |
| `<Suspense>` | **0.054〜0.088秒** | 2.09〜2.12秒 |

`<Suspense>` の時は、137ms でプロフィールと「投稿を読み込んでいます…」（8.9KB）が届き、2157ms に一覧が差し込まれた。一覧は `<Posts>` の中で頼まず、ページの頭で頼んでおいて約束（Promise）を渡す（中で頼むと、プロフィールを待ってから頼むことになる）。状態コードは最初の1バイトで 200 に決まるので、ない人の 404 はプロフィールを待ってから判断する。

## ステップ5: 作り置きと消し方

Next.js 16 の Cache Components（`cacheComponents: true`・`partialPrefetching: true`）にした。Cookie を読む部分（ナビ・タイムライン・承認待ち・設定・プロフィールの中身）を `<Suspense>` の中に移すと、全ページが ◐（作り置きの殻 ＋ 毎回流す中身）になった。

**作り置きするのは全員に同じ部分だけ**（[web/src/lib/public.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/lib/public.ts)）: トークンを付けずに Go を呼ぶプロフィール（札 `user:<名前>`）と投稿の一覧（札 `posts:<名前>`）を `'use cache'` にし、寿命は `revalidate: 300`（消し損ねても5分で作り直す）。ログインしている人に見せるフォローの状態・自分のいいね・鍵アカウントの投稿は、これまでどおり毎回トークン付きで Go に聞く。`'use cache'` の中では `cookies()` を読めない決まりなので、作り置きにトークンが混ざる道がない。

| `/u/alice` を10回開く | 時間の中央値 | Go に届いたリクエスト |
|---|---|---|
| ログインしていない | 15.2ms | **0** |
| carol（ログイン中） | 16.7ms | 20（フォローの状態と投稿の一覧を毎回） |

**消す合図は2つの経路**:

- BFF の Server Action から `updateTag`（[web/src/app/actions.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/app/actions.ts)）。鍵の有無は投稿の一覧の見え方も変えるので、設定の保存では `user:` と `posts:` の両方を消す
- BFF を通らずに Go のデータが変わった時（Go を直接呼ぶ・ほかのクライアント）は、Go が BFF の `/api/revalidate` に札を知らせ（[api/notify.go](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/api/notify.go)）、BFF が `revalidateTag(札, { expire: 0 })` で消す（[web/src/app/api/revalidate/route.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/app/api/revalidate/route.ts)）。Go と共有する値を `Authorization: Bearer` で確かめる（なし・違う値は 401、知らない形の札は捨てる）。知らせは待たずに送り、届かなければ寿命の5分で古さが止まる

u01 が **Go を直接呼んで**、表示名を変えて鍵をかけた後、ログインしていない人が `/u/u01` を開いた（[e2e/step5.sh](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/e2e/step5.sh)）:

| | 1秒後 | 10秒後・11秒後 | BFF が Go に聞き直した回数 |
|---|---|---|---|
| Go からの知らせなし | **表示名は古いまま、投稿3件が見える**（Go に直接聞くと 403） | 同じ | 0 |
| 知らせあり | 「ユーザー01（鍵）」・投稿0件・🔒 | 同じ | 2（プロフィールと一覧を作り直した分） |

知らせがないと、鍵をかけた投稿が作り置きから最大5分見え続ける。作り置きの古さは「表示が古い」だけでなく、見える範囲の決まりを Go に置いた意味を失わせる。BFF の画面の設定から鍵をかけた時は、知らせを止めても `updateTag` で保存の直後に🔒になった（[e2e/step5.mjs](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/e2e/step5.mjs)）。

**Cache Components にして崩れたこと**:

- **ログインしていない時の `/` が `/login` へ 307 で送られなくなった**。殻を先に 200 で送ってから中身の `redirect` が動くので、`<meta http-equiv="refresh" content="1;url=/login">` とクライアントでの切り替えになった（殻が一瞬見え、JS なしだと1秒待つ）。[web/src/proxy.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/proxy.ts) で、ログインが要るページに Cookie がなければ描く前に 307 を返すようにした（Cookie があるかだけを見て DB は引かない。古い Cookie は中身の `redirect` で送る）
- ステップ4の `/lab/timeline`（GET の Route Handler）が、ビルドの時に作る静的なもの（○）になり、`LAB` が空のビルドで 404 が焼き付いた。Route Handler もページと同じく、リクエストの情報を読む前の部分は事前に作られる。先頭で `await connection()` を呼んだ

## ステップ6: エラーの伝え方

直す前に、Playwright（[e2e/step6.mjs](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/e2e/step6.mjs)。ログイン・表示・投稿を命令に分け、場面の切り替えは bash から）で、利用者に何が見えるかを記録した:

| 場面 | 直す前 | 直した後 |
|---|---|---|
| 空白だけの投稿 | `string doesn't match the regular expression "\S"`（kin-openapi の英語の内部の文言） | 「空白だけでは投稿できません」 |
| 281文字（ブラウザの `maxlength` を外して） | `maximum string length is 280` | 「本文は280文字以内にしてください」 |
| 投稿の時だけ Go が 503 | `Service Unavailable` | 「いま処理できません。時間をおいてもう一度試してください」 |
| Go が落ちている・DB が落ちている | 200 のまま、Next.js の既定の英語の画面 `This page couldn't load … ERROR <番号>`（枠ごと置き換わる） | 枠は残り、本文に「いま表示できません … 問い合わせ番号: <番号>」と「もう一度」 |
| Go の署名の鍵を替えた（手元のアクセストークンが全部無効） | タイムラインがエラーの画面、プロフィールは「投稿を読めませんでした」 | **普通に表示**（リフレッシュは1回） |

**入力の誤り**: Go は利用者向けの文を持たず、機械が読める理由を返すことにした。仕様の `FieldError` に `code`（`required`・`minLength`・`maxLength`・`pattern`・`format`・`type`・`unknownField`・`invalid`）と `limit` を足し、Go は kin-openapi の `SchemaError.SchemaField`（落とした決まりの名前）と `Schema.MaxLength` から埋める（[api/problem.go](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/api/problem.go)）。画面の言葉は BFF が `code` とフィールドの名前から作る（[web/src/lib/errors.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/lib/errors.ts)）。別の画面（スマホアプリなど）が同じ API を使っても、それぞれの言葉で出せる。空の本文は `minLength` と `pattern` の2つが返るので、1つのフィールドに1つだけ出す。投稿の欄に `maxLength={280}` を足すと、Playwright で281文字を入れても280文字に切り詰められて投稿された。ブラウザでの確かめは親切で、守りは Go。

**状態コードごとの扱い**: 400 はフィールドごとの文、403・404・409 は Go のハンドラーが利用者向けに書いた日本語の `detail`、401 は「ログインが切れています」、それ以外（5xx・知らないもの）は Go の `detail` を出さず決まった文にした。Go の 500 は `detail` なしで返し、理由はログにだけ残す（DB を止めた時の `FATAL: terminating connection due to administrator command`）。

**つながらない時**: openapi-fetch は Go につながらないと例外（`TypeError: fetch failed`）を投げ、Server Action の例外はページのエラーの画面まで上がる。フォームの Server Action は `guard` で包み、例外を決まった文にした（`redirect` も例外の形をしているので、`unstable_rethrow` で通す）。ページは [web/src/app/error.tsx](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/app/error.tsx) で受け、`retry`（16.3 で正式な名前になった）で「もう一度」を出す。ブラウザのコンソールには React のエラー #441 が出るが、これは「Server Components の描画の失敗で、本番では中身を省き digest を付けた」という意味で、画面の問い合わせ番号（digest）と同じ番号でサーバーのログに理由（`getaddrinfo ENOTFOUND api`）が残る。

**DB が落ちた時**: BFF のセッションの表も同じ PostgreSQL にあるので、Go を呼ぶ前にセッションを読む段階で失敗した。ルートのレイアウトのナビで投げるとレイアウトごとエラーの画面になるので、ナビは読めなければ空にした（「ログインしていない」のナビを出すと、ログイン中の人に紛らわしかった）。

**Go の 401**: BFF が更新するのは「期限が近い時」だけだったので、期限内に無効になったトークン（署名の鍵の入れ替えなど）では、使えるリフレッシュトークンを持っていても画面ごと失敗した。openapi-fetch のミドルウェアで、401 を受けたら一度だけ更新して呼び直す（[web/src/lib/bff.ts](https://github.com/mtkhash/poc-sandbox/blob/day25/day025/web/src/lib/bff.ts)。本文は呼ぶ前に写しておく）。更新はステップ3の行のロックを通し、待っている間に別のリクエストが更新し終えていれば（表のトークンが断られたものと違えば）それを使う。更新できなければログインの画面へ。

**扱われなかった失敗**: プロフィールの画面は、ログイン中の人の分を先に頼んでおく（ステップ4）。プロフィールで失敗すると、先に頼んだ分を誰も待たなくなり、web のログに `unhandledRejection` が出た。頼んだ時点で `.catch(() => {})` を付け、待つ側には、これまでどおり失敗が届くようにした。

## ステップ7: まとめ

### つなぎ目ごとに、どこで何を守ったか

| つなぎ目 | 決めたこと | 決めた理由（測ったこと） |
|---|---|---|
| 見える範囲 | Go の `canSeeSQL` の1か所 | BFF の `bind` の値は平文で書き換えられる（3）。BFF の作り置きが古いと Go の判断を通らずに見える（5） |
| 約束（型） | 仕様から Go と TS を生成し、`check-generated.sh` で生成し忘れを止める | 片方だけ生成し直すと型でも捕まらず画面が空になった（2）。配列の並べ方（`explode`）は型に入らず 400（4） |
| ブラウザ ↔ BFF | ランダムな値の Cookie `sid`、トークンの組は BFF の表に暗号化して置く | Cookie に入れる方式は、ログアウト後も写しが期限まで使え、同時の更新を絞れない（3） |
| BFF ↔ Go | 短い期限の JWT。期限の手前と 401 の時に、行のロックを通して1本だけ更新 | ロックなしでは複数のタブで本人がログアウトされた（3）。鍵を替えても画面が崩れない（6） |
| 集約 | Go の JOIN（1段）。部品に分けるのはサービスが分かれた時 | 時間は往復の段の数 × 遅れ（30ms で 1段 34ms・41段 1.5秒）（4） |
| 作り置き | 全員に同じ部分だけ。消す合図は Server Action の `updateTag` と Go からの知らせ | 知らせがないと、鍵をかけた投稿が最大5分見えた（5） |
| エラー | Go は `code`・`limit` を返し、言葉は BFF。5xx の中身は出さず digest だけ | kin-openapi の英語がそのまま画面に出ていた（2・6） |

### これまでの day と比べて

| | 型の受け渡し | 守り（見える範囲） | ログインの印 | 作り置きを消す |
|---|---|---|---|---|
| day19（MERN） | なし | Express | — | — |
| day21（Next.js ＋ Supabase） | Supabase の生成 | DB（関数・GRANT） | — | `updateTag`・DB のトリガー |
| day22（T3） | tRPC（同じ TS の型） | tRPC の手続き | — | — |
| day23（Go） | 仕様 → Go | Go のハンドラー | Cookie か JWT のどちらか | — |
| **day25（Go ＋ Next.js）** | 仕様 → Go と TS（2回写す） | **Go**（BFF は画面の都合だけ） | 区間で分ける（Cookie → JWT） | Server Action と Go からの知らせの2経路 |

コードは、Go 1355行（生成を除く。生成は 3567行）、Next.js 1013行（生成を除く。生成は 1168行）、仕様 881行。

| | 楽になった・はっきりした | 追いにくくなった・新しい落とし穴 |
|---|---|---|
| 2つに分ける | 守りは Go の1か所。ブラウザにトークンも Go の場所も出ない | つなぎ目ごとに約束がずれる（生成し忘れ・配列の並べ方・エラーの言葉） |
| 認証 | 区間ごとに向いた方式を選べる | BFF に台帳とロックが要る。複数のタブ・鍵の入れ替え・401 を自分で扱う |
| Next.js 16 | Cache Components で全員に同じ部分だけを作り置き、`<Suspense>` で遅い部分を後回しにできる | 殻を先に送るので、`redirect` が 200 の後の meta refresh になる。GET の Route Handler も事前に作られる |
| 作り置き | Go への問い合わせが 0 になる | 消す合図が2経路要る。古さが見える範囲の決まりを破る |

**ここまでの流れ**: day22 までは1つの言語・1つのプロセスの中で、型も守りも作り置きも完結していた。2つに分けると、それぞれは単純なまま、つなぎ目に「約束を2回写す」「ログインの印を区間で持ち替える」「作り置きを外から消す」「エラーの言葉を持ち替える」の仕事が生まれた。どれも、データを持つ Go に守りを置き、BFF は画面の都合と、つなぎ目の仕事を受け持つ、という分け方で整理できた。BFF のセッションの表を Go と同じ PostgreSQL に置いたので、DB が落ちると BFF ごと止まる（6）。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 約束（型）: OpenAPI から Go と TS を生成すれば、ずれに気づけるか | 両方を生成し直せば `tsc` とビルドで止まる。片方を忘れると何も止まらず画面が空になったので、生成し直して差を見るスクリプトにした。配列の並べ方は型に入らない（2・4） |
| 認証: ブラウザ ↔ Next.js は Cookie、Next.js ↔ Go はトークンの2段でよいか | よい。ただし BFF に台帳（暗号化）と行のロックが要り、401 の時の更新も足した（2・3・6） |
| 権限の置き場所: Go に置けば、BFF を通らなくても守れるか | 守れた（Go を直接呼んでも 403・404）。BFF の作り置きが古いと破れるので、Go から知らせる（1・5） |
| 集約: Go がまとめるか、BFF が組み立てるか | 今は Go の JOIN が速く単純。BFF で組み立てる形は、一部が落ちても出せる・遅い部分を後回しにできる時に活きる（4） |
| 作り置きと消し方 | 全員に同じ部分だけを作り置きし、Server Action と Go からの知らせの2経路で消す（5） |
| エラーの伝え方 | Go は理由の `code`、言葉は BFF。5xx・つながらない時は中身を出さない（6） |

## 後片付け

- 手元: `docker compose --profile web down -v`（コンテナと DB のボリューム）、`day25-api`・`day25-web`・Playwright（`mcr.microsoft.com/playwright:v1.64.1-noble`）のイメージ、`web/node_modules`・`web/.next`・`e2e/node_modules` を消した。`golang:1.27-alpine`・`postgres:18-alpine`・`node:24-alpine` のイメージは残す
