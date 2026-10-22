# day33: Docusaurus で SNS の開発者向けドキュメント（PoC）

アイデアメモの「ドキュメントサイト」。SNS（[products/sns/](../products/sns/README.md)）の外向けの API（day27 の `/v2`・`/v1`）を使う人に向けたドキュメントを、Docusaurus で PoC として作る。作り込むのではなく、何ができて、どこで詰まるかを確かめる。

## ステータス

完了

## 位置づけ

- サイトは `day033/site/`（Docusaurus 3.10.2）。公開しない。ずっと育てることになったら `products/` へ移す
- リファレンスの元は外向けの仕様 `products/sns/api/oapi/v2.yaml`・`v1.yaml`（外向けの 15 の操作）。`openapi.yaml` は内部の操作（BFF だけが呼ぶ `/me/email` など）を含むので使わない
- 比べる相手は、同じ中身を Astro Starlight で作ったもの（`day033/starlight/`）と、day27 で Go が出している Redoc のページ（`/docs/v2`・`/docs/v1-to-v2`）

## 進め方

1=準備、2=手引きのページ、3=API のリファレンス、4=版の管理と検索、5=Starlight で同じものを作る、6=ビルドと比べる・CI、7=まとめ

| ステップ | やること |
|---|---|
| 1 準備 | 雛形（classic・TypeScript）から見本のページを消し、日本語・サイトの名前・ナビを設定する |
| 2 手引きのページ | 「はじめに（API キーの発行と最初の呼び出し）」「回数の制限（429・`Retry-After`・`RateLimit`）」「エラー（Problem Details）」の3枚を Markdown（MDX）で書く。MDX で `<`・`{` が壊れる所、コードのタブ（curl・JavaScript）を試す |
| 3 API のリファレンス | `v2.yaml` から、操作ごとのページを生成する（`docusaurus-openapi-docs`）。内部の操作が載らないこと、仕様を変えて生成し直した時の差を見る |
| 4 版の管理と検索 | docs の版を API の `v1`・`v2` に合わせる（v1 には終わりの知らせ）。日本語の全文検索（`@easyops-cn/docusaurus-search-local`）で、日本語の言葉が引けるか |
| 5 Starlight で同じものを作る | 同じ手引きの3枚と、同じ `v2.yaml` からのリファレンス（`starlight-openapi`）を Astro Starlight で作る。版の管理と検索（Pagefind）は何で代わるか |
| 6 ビルドと比べる・CI | Docusaurus・Starlight のビルドの時間・出力の大きさ・ブラウザに送る JS・壊れたリンクで止まるか・日本語の検索。day27 の Redoc（Go が1枚の HTML で出す）とも、書く手間・仕様とのずれの防ぎ方を比べる。GitHub Actions で、サイトか外向けの仕様が変わった時だけ Docusaurus をビルドし（壊れたリンク・MDX で止める）、`v2.yaml` から生成し直したリファレンスがコミット済みと違えば失敗させる（SNS の `check-generated.sh` と同じ考え方）。成果物に残すだけで公開しない |
| 7 まとめ | 表にまとめ、後片付け |

## 確かめたいこと

| 確かめたいこと | 結果 |
|---|---|
| 手書きの手引きと、仕様から作るリファレンスを、1つのサイトにまとめられるか | できた。どちらも、サイドバーで手引き→リファレンスの順に並ぶ（Docusaurus は生成した `sidebar.ts` を `sidebars.ts` で取り込む。Starlight は `openAPISidebarGroups`〔版ごとに分けるなら固定の印〕） |
| 外向けの仕様だけを載せ、内部の操作を出さずに済むか | 済んだ（15操作）。元を外向けの `v2.yaml`・`v1.yaml` にしたため。ただし仕様の文章（`securitySchemes` の説明）に内部の口の名前を書くと、そのまま出る |
| docs の版を、API の版（v1・v2）に合わせられるか | できた。Docusaurus は `docs:version`＋`banner: 'unmaintained'`、Starlight は `starlight-versions`（リファレンスは版の対象外なので `v1.yaml` を別のスキーマで足す）。どちらも版の手引きはコピーになり、共通の直しは両方に要る |
| 日本語の検索が引けるか | 引ける。Docusaurus は `language: ['ja']` だけにする（`['ja','en']` だと分かち書きされない）。Starlight（Pagefind）は設定なし。スキーマの項目名・タグの説明まで引けるのは Starlight だけ |
| Starlight と比べて、何が違うか（送る JS・検索・版の管理） | JS は Docusaurus 約6.3 MB（API を試す欄の部品が全ページに入る）に対し Starlight 約102 KB。ビルドは 6.1 秒と 3.3 秒。壊れたリンクは Docusaurus が既定で止め、Starlight は検証プラグインを足す。リファレンスの更新は、Docusaurus が clean→gen（生成物をコミット）、Starlight はビルドで直接読む。構造・ダークモードの色は Starlight が好み |
| day27 の Redoc と比べて、何が増えて何が減るか | 増える: 手引き・版ごとのページ・横断の日本語検索。減る: 仕様と同じものを出す安心（手引きがずれうる）と、Go に入って別の置き場所が要らない手軽さ。外向けの仕様を読む人向けなら Redoc で足りる。手引きを書くなら Starlight |
| 仕様を変えて、ドキュメントの生成し直しを忘れた時に、CI で止まるか | 止まる設計にした（`gen-api` の後に `docs/api/` の差分で失敗）。手元では、仕様を変えると生成物に差が出ることを確かめた。GitHub 上ではまだ動かしていない。要点: `gen-api-docs` は上書きしないので `clean` が先 |

## 記録

### ステップ1 準備

雛形（classic・TypeScript）から見本の blog・tutorial・トップページを消し、`i18n` を `ja`、docs を `routeBasePath: '/'`、blog を無効にした。`build`・`tsc` は通る。

### ステップ2 手引きのページ

`site/docs/` に `intro.mdx`（API キー・最初の呼び出し・投稿）、`rate-limit.mdx`、`errors.mdx` を書いた（元は `v2.yaml` と day27）。コードのタブ（`Tabs`／`TabItem`、`groupId="lang"` で curl と JavaScript の選択がページをまたいで揃う）はそのまま動き、`build` も通る。

MDX で壊れるかの試し（本文に書いた時）:

| 書き方 | 結果 |
|---|---|
| `1<=n<=50`、`1 < 2`（`<` が地の文） | **ビルドが落ちる**（MDX が JSX の開始と読む） |
| `{name}`（`{` が地の文） | **ビルドが落ちる**（JS の式と読む）。`.md` でも同じ（Docusaurus 3 は `.md` も MDX で読む） |
| `` `{"a":1}` ``（インラインのコード） | 通る |
| コードブロックの中の `{"a": <1>}` | 通る |

地の文では、`<` は `&lt;` かコードにし、`{` はコードにする。仕様の説明（パスの `{postId}` など）を地の文に貼る時に踏む所。

### ステップ3 API のリファレンス

`docusaurus-plugin-openapi-docs`・`docusaurus-theme-openapi-docs`（5.2.0）を入れ、`v2.yaml` から操作ごとのページを `site/docs/api/` に生成した（`docItemComponent: '@theme/ApiItem'`、`sidebarOptions.groupPathsBy: 'tag'`）。生成の元は `../../products/sns/api/oapi/v2.yaml`（コピーしない）。

- **15 の操作**が生成された（`v2.yaml` の操作数と同じ）。`/me/email`・`/me/api-keys` などの内部の操作のページはない。ただし `apiKey` の説明文（`securitySchemes`）に `POST /me/api-keys` と書いてあり、そのまま出る。**仕様の文章に内部の口の名前を書かない**ことで防ぐ
- 生成した `sidebar.ts` は `export default` が配列なので、`sidebars.ts` では `items: apiSidebar` で受ける（`.apisidebar` を取ると undefined で落ちる）
- サイドバーの名前は `summary` がそのまま使われる。長い `summary`（「プロフィール（鍵アカウントでも、…）」）はサイドバーで読みづらい → 仕様の `summary` は短く、補足は `description` へ
- **`gen-api-docs` は、もうあるファイルを上書きしない**。仕様を変えたら `clean-api-docs all` → `gen-api-docs all` の順（`gen` だけだと何も出ず、古いままで気づかない）。この順なら2回続けても差は 0（決定的）
- 仕様を変えて（`summary` と `maxLength`）作り直すと、`*.api.mdx`・`create-post.RequestSchema.json` などに差が出る。→ CI は「clean → gen → `git diff --exit-code docs/api`」にする
- `docsPluginId` を間違える（`classic`）と、エラーなく `info_path` がずれたものができる。docs のプラグイン id は preset では `default`

### ステップ4 版の管理と検索

**版の管理**: Docusaurus の docs の版を API の版に合わせた。
- `v1.yaml` から v1 のリファレンスを生成した状態で `docusaurus docs:version v1` を実行し、`versioned_docs/version-v1/` に凍結した（day27 の「v1 を凍結」と同じ形）。その後 `specPath` を `v2.yaml` に戻し、`docs/`（current）を v2 にした
- 設定: `lastVersion: 'current'`（v2 が `/`）、`versions.current.label: 'v2'`、`versions.v1: {label: 'v1（非推奨）', banner: 'unmaintained', path: 'v1'}`、ナビに `docsVersionDropdown`
- v1 のページ（`/v1/…`）には、Docusaurus の警告帯（`unmaintained`）が出る。仕様の説明にある終了日（2027-04-20）は、v1 の `intro.mdx` に `:::danger` で手で書き足した（警告帯の文は版ごとの設定では変えにくい）。v1 の手引きも手で直した（URL を `/v1`、`limit` を 100 まで、v2 との違い）
- v1 のリファレンスの中身は v1 の仕様（`likeCount`・`likedByMe`）、v2 は `likes: {count, byMe}`。操作のページの「はじめに」へのリンクも版の中に閉じる（`/v1/api/sns-api`）
- **凍結の代償**: v1 の手引きは `versioned_docs/` にコピーされ、以後は v2 の手引きの直しが自動では届かない（共通のバグの直しは両方に入れる）。`prestart`・`prebuild` の `gen-api` が作り直すのは current（v2）だけ

**日本語検索**（`@easyops-cn/docusaurus-search-local`、`hashed: true`）: 版ごとに別の索引（current は `search-index.json`、v1 は `v1/search-index.json`）ができ、今開いている版の中だけを引く。
- `language: ['ja','en']` にすると、クライアントの検索が日本語を分かち書きしない（`language` が1つの時だけ `lunr.ja` の分かち書きを使う）。「荒らしの判定」が 0 件になった → **`['ja']` だけ**にして、`removeDefaultStopWordFilter: true`（`after` などを落とさない）にした。英語の語（`Retry-After`）は引ける
- 本物のブラウザ（Playwright）で検索ボックスに入力した結果:

| 入力 | 結果 |
|---|---|
| 鍵アカウント・フォローする・荒らしの判定・回数の制限・API キー・エラー | 引ける（タイトル・見出し・本文の抜粋に出る） |
| Retry-After・429 | 引ける |
| タイムライン | 0件（ページの文章に、その語がない。`getTimeline` の `summary` は「自分とフォロー…」） |
| 非推奨（v2 のページから） | 0件（v1 の索引は別。v1 のページからなら引ける） |
| likeCount（v2 のページから） | 0件。v1 でも「警告の文」にだけ出て、スキーマの表の項目名は出ない（表は JSON から画面で描くので索引に入らない） |

- 検索は `build` と `serve` でだけ動く（`npm start` では索引がない）
- 索引の大きさ: current は約 176 KB（`build/search-index.json`、`['ja','en']` の時の値）

### ステップ5 Starlight で同じものを作る

`day033/starlight/`（Astro 7 + Starlight 0.42、`starlight-openapi` 0.27、`starlight-versions` 0.10）。手引き3枚は Docusaurus の MDX から移した（`Tabs`→Starlight の `<Tabs syncKey>`、`:::warning` はそのまま、`:::danger[題]` は題を `[]` に書く、見出しの `# タイトル` は不要〔タイトルは frontmatter から〕）。ビルドは通り、43ページ（v2・v1 の手引きとリファレンス）。

- **リファレンス**: `starlight-openapi` に `v2.yaml` を渡すだけ。生成ファイルが出ない（ビルドの時に仕様から直接ページを作る）ので、Docusaurus の `clean-api-docs`→`gen-api-docs` に当たる手順がない。仕様を直してビルドし直せば更新される。ページの URL は `operationId` 由来（`/api/operations/createpost/`）。サイドバーの名前は Docusaurus と同じく `summary`（長いと読みづらい）
- **版の管理**: `starlight-versions` に `{slug: 'v1'}` を渡すと、ビルドの時に現在の docs を `src/content/docs/v1/` にコピーし、`src/content/versions/v1.json` にサイドバーを書く。版のプルダウンが出る。Docusaurus の `docs:version` に当たる。**ただしリファレンス（OpenAPI のページ）は版の対象外**: v1 は `v1.yaml` を別のスキーマ（`base: 'v1/api'`）として足した
  - 版ごとのサイドバーに v1 のリファレンスだけを出すのに詰まった。`openAPISidebarGroups` は全部のスキーマを1つに展開してしまうので、スキーマごとに `sidebar.group` で置き場所の印を作る。`createOpenAPISidebarGroup()` の印は毎回ランダムで `v1.json` に書けないため、固定の印（`Symbol(openapi-v1)` など）を自分で作り、`v1.json` を手で直した（`versions[].sidebar` の設定は、コピーの時には使われなかった）
  - v1 の手引き（URL・`limit`・「2027-04-20 に止める」の案内）は、コピーの後で手で直した。Starlight には版ごとの警告帯がない（Docusaurus は `banner: 'unmaintained'` で出る）
  - コピーされた後は、Docusaurus と同じく v2 の手引きの直しは届かない
- **検索**: Pagefind（標準で入っている）。設定なしで日本語が引ける（`lang="ja"` を見て分かち書きする）。本物のブラウザで試した結果:

| 入力 | Starlight（Pagefind） | Docusaurus（lunr） |
|---|---|---|
| 鍵アカウント・フォローする・荒らしの判定・回数の制限・Retry-After・429 | 引ける | 引ける |
| タイムライン | **引ける**（`tags` の説明「投稿・いいね・タイムライン」が索引に入る） | 0件 |
| likeCount（v1 のページから）・likes（v2） | **引ける**（スキーマの項目名がサーバー側で HTML になるので索引に入る） | 0件（表は画面で描くので入らない） |
| 非推奨 | v2 のページからは 0 件、v1 のページから 4 件 | 同じ（版ごとの索引） |

- 索引の大きさ: Pagefind は `dist/pagefind/` が 796 KB（ファイルが断片に分かれ、検索した語の分だけ読む）。Docusaurus は `search-index.json` が current 148 KB・v1 164 KB（開いた時に1つを丸ごと読む）
- 気づいた警告: `The collection "i18n" does not exist or is empty`（`content.config.ts` に i18n の収集がない。日本語の画面の文言は Starlight 標準の訳が出ていて、動作に問題はなかった）

### ステップ6 ビルドと比べる・CI

同じ内容（手引き3枚＋v2・v1 のリファレンス15操作ずつ＋版の切り替え＋日本語検索）での比較。Mac（Apple Silicon）・Node 26.9 での1回ずつの数字なので、傾向として見る。

| | Docusaurus 3.10.2 | Starlight 0.42（Astro 7） |
|---|---|---|
| ビルド（キャッシュなし） | 6.1 秒（リファレンスの作り直し込み） | 3.3 秒（Pagefind の索引込み） |
| 2回目 | 3.7 秒 | 2.7 秒 |
| 出力（HTML ページ数） | 8.2 MB（40） | 4.3 MB（43。v1 の手引き＋リファレンスを含む） |
| 手引きのページを開いた時の JS | **22 ファイル・約 6.3 MB**（展開後） | 7 ファイル・約 102 KB |
| リファレンスのページ | 31 ファイル・約 6.5 MB | 同じ 102 KB（HTML が 108 KB と重い） |
| 検索の索引 | `search-index.json` 148 KB（開いた時に丸ごと） | Pagefind 796 KB（断片に分かれ、必要な分だけ） |
| 壊れたリンク | **止まる**（`onBrokenLinks: 'throw'`。地の文の `<`・`{` も止まる） | **既定では通る**。`starlight-links-validator` を足すと止まる（存在しないアンカーも） |
| 仕様を直した時 | `clean-api-docs` → `gen-api-docs`（`prestart`・`prebuild` で自動）。生成物は `docs/api/` に出る | ビルドで仕様を直接読む。生成物なし |

- **Docusaurus の JS が重い理由**: 全ページで読む最大のチャンクが 5.1 MB（gzip で 1.6 MB）。`docusaurus-theme-openapi-docs` の「API を試す」欄とコードの例の生成が、手引きのページにも入る（手引きを開くだけでも読む）。リファレンスを載せなければここまで重くならないはず（今回は測っていない）。Starlight は HTML をサーバー側で作るので JS がほぼ要らない
- Starlight のリファレンスは、スキーマも HTML で書き出すので HTML は大きい（`createpost` が 108 KB）。一方で JS は増えない

**day27 の Redoc**（Go が `/docs/v2` に1枚で出す）との比較:

| | Redoc（day27） | Docusaurus / Starlight |
|---|---|---|
| 手引き（キー・回数の制限・エラー） | ない（仕様の `description` に書く範囲） | 書ける（今回の3枚）。ただし手で書くので、仕様とずれうる |
| 仕様とのずれの防ぎ方 | Go が埋め込んだ仕様と**同じものを表示**するので、ずれない | リファレンスは仕様から作るが、手引きは別。ずれは人が気づくしかない（CI で止められるのはリファレンスの生成漏れまで） |
| 版 | `/docs/v1`・`/docs/v2` の別ページ | 版の切り替え＋版ごとの手引き（コピーなので、共通の直しは両方に要る） |
| 検索 | Redoc 内の検索 | 日本語の全文検索（手引きとリファレンスを横断） |
| 置き場所・運用 | Go のバイナリに入る（別のサーバー・デプロイが要らない） | 静的ファイルを別に置く（公開先と、仕様が変わった時の再ビルドが要る） |
| 手間 | ほぼゼロ | サイトの保守（ライブラリの更新・版の管理・見た目）がある |

**CI**（[.github/workflows/day33-docs.yml](../.github/workflows/day33-docs.yml)。`day033/**` か `v1.yaml`・`v2.yaml` が変わった時だけ。成果物に残すだけで公開しない。zizmor は指摘なし）:
- Docusaurus: `npm run gen-api`（clean → gen）をしてから、`scripts/check-generated.mjs` で `docs/api/` がコミット済みと違えば失敗（追加・削除も含む）。次に `npm run build`（壊れたリンク・MDX の書き間違いで止まる）、`tsc`
- Starlight: `npm run build`（`starlight-links-validator` が止める）
- **最初の版は GitHub で落ちた**: `*.api.mdx` の frontmatter の `api:` は操作の定義を zlib で圧縮した base64 で、圧縮の出力が Node のバージョン（手元 26・CI 24）で変わり、中身が同じでも 15 ファイルが「違う」になった。`git diff` のような文字列の比べ方は、生成物に圧縮が混じると使えない → `scripts/check-generated.mjs` が `api:` を展開して比べる（圧縮だけの違いは通り、中身の変更・ファイルの追加は落ちる。手元で3通りを確かめた）
- 仕様を変えて作り直すと差が出ること（`clean` → `gen` の順で）は、手元の試しで確かめた。ワークフローは PR で動かした（上の落ち方を踏んで直した）
- Node は 24（Astro 7 は 22.23.4 以上が要る）

**好み**（ダークモードで両方を見た感想）: 色味・構造ともに Starlight が好み。Docusaurus の色は `custom.css` の変数で寄せられるが、構造（ページの作り・サイドバー）は変えにくい。

### ステップ7 まとめ

- 手引きも書く開発者向けドキュメントなら **Starlight**。JS が軽く、設定なしで日本語の検索が引け、スキーマの項目名まで索引に入り、仕様を直接読むので生成物の管理がない。弱いのは、壊れたリンクの検証を足す必要があること、版ごとの警告帯がないこと、リファレンスの版を自分で分けること
- Docusaurus は、版の管理・警告帯・壊れたリンクの検知が最初から揃っているのが強み。重さは `docusaurus-theme-openapi-docs` が主因（リファレンスを載せなければ軽いはず。今回は測っていない）
- 外向けの仕様を読むだけなら day27 の Redoc で足りる
- 続けるなら: Starlight を `products/` へ移す。その時の宿題は、①コピーでない版の持ち方（手引きの共通部分）、②仕様の `summary` を短くする、③`i18n` の警告、④ワークフローを GitHub で一度動かす、⑤公開先と再ビルドのきっかけ（仕様が変わった時）
- 後片付け: `site/build`・`site/.docusaurus`・`starlight/dist`・`starlight/.astro` は消した（`.gitignore` 済みで、ビルドで戻る）。開発サーバーは止めてある
