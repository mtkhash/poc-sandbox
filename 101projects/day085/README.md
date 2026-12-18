# day85 アクセシビリティ

SNS（[products/sns/](../products/sns/README.md)）を、自動の検査（axe-core）・キーボードだけ・スクリーンリーダー（VoiceOver）で確かめ、WCAG 2.2 AA に向けて直す。自動の検査で見つかる範囲と、人が触って見つかる範囲を比べる。

ステップ: 1=自動の検査、2=キーボードだけ、3=スクリーンリーダー、4=直して測り直す、5=変化を知らせる、6=拡大と小さい画面、7=まとめ

## ステータス

完了

```sh
cd products/sns && docker compose --profile web up -d --build
cd day085 && npm install && node step1.mjs > step1.tsv   # 利用者 d85a・d85b と画像付きの投稿を作り、各画面を明暗で検査
node step2.mjs > step2.txt   # ホームの Tab の止まる所・印・Tab だけで投稿していいね
node step3.mjs > step3.txt   # d85b のいいねで知らせを出し、止まる所ごとのツリーの節・見出し・リンクの一覧・ログインの失敗の後
# 直した後（web を作り直してから）
node step1.mjs > step4-axe.tsv && node step4.mjs > step4.txt
node step5.mjs > step5.txt   # 送信中の止めの有無で Enter 3 回、知らせの入れ物とフォーカス
node step6.mjs > step6.txt   # 320px と 1280px で横の幅・はみ出し・24px 未満の押す所（SUFFIX=-after で画像の名前を変える）
```

## ステップ1: 自動の検査

[step1.mjs](step1.mjs) で、Playwright と `@axe-core/playwright` 4.14.1（タグ wcag2a〜wcag22aa と best-practice）を、8 画面 × 明暗（`colorScheme`）で走らせた（結果は [step1.tsv](step1.tsv)）。要確認（incomplete）は 0 件。

| 画面 | 明 | 暗 |
|---|---|---|
| ログイン・ログイン（エラーの後）・登録・リセット | 0 | 各 1（color-contrast） |
| ホーム | 2（label・page-has-heading-one） | 3 |
| プロフィール（画像付きの投稿） | 1（link-name） | 2 |
| 設定 | 0 | 1（ボタン 6 個） |
| 承認待ち | 0 | 0 |

コードを読んで先に決めた 10 個の問題との対応:

| # | 問題 | axe |
|---|---|---|
| A | 投稿の欄にラベルがなく、placeholder だけ | 通る（`non-empty-placeholder` を名前と認める） |
| B | 画像を選ぶ欄にラベルがない | `label`（critical） |
| C | サムネイルのリンクが `alt=""` で名前が空 | `link-name`（serious） |
| D | いいねの名前が「♥ 3」だけ | 見ない |
| E | 知らせの `aria-label` が未読の数を隠す | 見ない |
| F | エラーの文が入力に結び付いていない | 見ない（エラーの状態でも 0） |
| G | 文中のリンクが周りと同じ色・下線なし | 通る（`link-in-text-block`: 色に頼っていない） |
| H | 暗い表示の青いボタン（白 / #4ea1ff） | `color-contrast`（約 2.7:1） |
| I | ホームに h1 がない | `page-has-heading-one`（best-practice） |
| J | 投稿した・失敗したが知らされない | 見ない |

- 見つかったのは 10 個のうち 4 個（WCAG の違反では 3 個）。axe は「名前があるか」を名前の計算（accname）どおりに見るので、placeholder でも名前があれば通り、名前が意味を成すか（D・E）、エラーとの結び付き（F）、変化の知らせ（J）は見ない
- G は見分ける手段がゼロでも、「色だけで見分けさせる」の形に当てはまらないので通る
- H は暗い表示でしか出ない。明るい表示だけを検査すると、全画面で 3 種類しか出ない

## ステップ2: キーボードだけ

[step2.mjs](step2.mjs) で、ホームを Tab で一巡し（止まる所ごとにフォーカスの前と後の画素を比べる）、Tab と Enter だけで投稿して、Space でいいねした（[step2.txt](step2.txt)）。

| 確かめたこと | 結果 |
|---|---|
| 止まる所（投稿 2 件） | 17 か所。ロゴ → ナビ 5 → 要約 2 → 投稿の欄・画像・投稿する → 投稿ごとに名前・いいね・消す |
| フォーカスの印 | 17 か所とも見える（`outline: auto 1px`、背景なしの `button.link` も） |
| 投稿の欄まで / 投稿するまで | Tab 9 回 / 11 回（うちナビが 6 回） |
| 投稿の直後のフォーカス | `<body>` |
| その後の Tab | 新しい投稿の名前のリンク（投稿するの次） |
| いいね（Space） | `aria-pressed` false→true、フォーカスはいいねに残る |

- 送信中の `disabled={pending}` で、フォーカスが次の描画の時に body へ落ち、disabled が解けても戻らない。それでも Tab が続きから進むのは、Chrome が外れた位置を次の Tab の起点として覚えているから
- CSS が outline を消していないので、Chrome の既定の枠（青と白の二重）が背景の色に関係なく全部に出る
- 本文へ飛ぶ口はない。読み上げソフトはランドマークで飛べるが、キーボードだけだとナビの 6 回を毎回通る

## ステップ3: スクリーンリーダー（アクセシビリティツリー）

VoiceOver を AppleScript で動かすには OS の設定を変える必要があるので、VoiceOver が読む元の Chrome のアクセシビリティツリーを CDP（`Accessibility.getPartialAXTree`・`getFullAXTree`）で取った（[step3.mjs](step3.mjs)、[step3.txt](step3.txt)）。

| # | ツリーの値 | 読み上げで起きること |
|---|---|---|
| B | `button "Choose Files"`、値 `"No file chosen"` | 名前はあるが、何のファイルか分からない |
| C | 画像のリンクの名前 `""` | リンクの一覧に空の行 |
| D | `button "♥ 1" pressed=true` が投稿の数だけ並ぶ | どの投稿のいいねか見分けられない |
| E | `button "知らせ"`（見た目は「知らせ2」） | 未読の数が読まれない |
| F | ログインの失敗の後、パスワードの欄に説明がない | 欄に戻っても「パスワード、必須」だけ |
| I | ホームの見出し `[]`（ログインは「ログイン」、プロフィールは名前） | 見出しで飛べない |

- ファイルの欄は、axe の `label` が作る人の付けた名前だけを見るので「名前なし」と出たが、Chrome は影の DOM のボタンの文字を名前にする。axe の違反と、ツリーの名前が空かは一致しない
- ログインの失敗の後、フォーカスはパスワードの欄に残った。Enter は欄の中の暗黙の送信で、disabled になるボタンにフォーカスが行かないため（ステップ2の投稿は、ボタンにフォーカスがあったので body に落ちた）。欄に残っても、エラーの文は説明に結び付いていないので聞こえない
- `aria-label="知らせ"` が中の文字（未読の数）を上書きする。ツリーで見て初めて分かり、axe は見ない

## ステップ4: 直して測り直す

`products/sns/web` を直した（[globals.css](https://github.com/mtkhash/poc-sandbox/blob/day85/products/sns/web/src/app/globals.css)・[layout.tsx](https://github.com/mtkhash/poc-sandbox/blob/day85/products/sns/web/src/app/layout.tsx)・[page.tsx](https://github.com/mtkhash/poc-sandbox/blob/day85/products/sns/web/src/app/page.tsx)・[PostList.tsx](https://github.com/mtkhash/poc-sandbox/blob/day85/products/sns/web/src/components/PostList.tsx)・[LikeButton.tsx](https://github.com/mtkhash/poc-sandbox/blob/day85/products/sns/web/src/components/LikeButton.tsx)・[notices.tsx](https://github.com/mtkhash/poc-sandbox/blob/day85/products/sns/web/src/components/notices.tsx)・[forms.tsx](https://github.com/mtkhash/poc-sandbox/blob/day85/products/sns/web/src/components/forms.tsx)）。

| # | 直し方 | ツリーの値（直した後） |
|---|---|---|
| A | 投稿の欄に見えるラベル（placeholder をやめる） | `textbox "いまどうしてる？"` |
| B | 画像の欄に見えるラベル | `button "画像（JPEG・PNG・WebP。任意）"` |
| C | サムネイルのリンクに `aria-label` | `link "画像 1/1 を開く（新しいタブ）"` |
| D | ♥ を `aria-hidden`、見えない文字（`.sr-only`）で「いいね」 | `button "いいね 2" pressed=true` |
| E | `aria-label` を外し、バッジに見えない文字「未読」「件」 | `button "知らせ 未読 2 件"` |
| F | `aria-invalid` と `aria-describedby`、エラーの文を label の外へ | 名前「パスワード（15文字以上…）」、説明「パスワードは15文字以上にしてください」、invalid |
| G | 文中のリンクに下線 | — |
| H | 暗い表示のボタンの文字を #0b1220 に（`--on-accent`） | — |
| I | ホームに h1「タイムライン」 | `heading "タイムライン"` |
| ＋ | 本文へ飛ぶリンク（フォーカスした時だけ見える） | 最初の Tab で見え、Enter→Tab で要約の欄へ |

測り直し（[step4-axe.tsv](step4-axe.tsv)・[step4.mjs](step4.mjs)・[step4.txt](step4.txt)）: 8 画面 × 明暗と、知らせのバッジのあるホーム（明暗）で、違反・要確認とも 0。

- 直す前の暗い表示のバッジ（白 / #ff6b9a、約 2.7:1、12.8px）は、違反でなく要確認だった。axe は文字「2」を「短すぎて本当の文字か判断できない」とし、コントラストが足りない時だけこれを出す。バッジの文字を #0b1220 にすると（約 7:1）消えた。違反の数だけ見ていると、1〜2 文字のバッジは漏れる
- エラーの文を `aria-describedby` で結んだ時、文が `<label>` の中にあったので名前にも入り、2 回読まれた（直す前も、項目のエラーは名前の一部として読まれていた）。label の外に出して名前と説明に分けた。axe はどちらも違反にしない

## ステップ5: 変化を知らせる

[forms.tsx](https://github.com/mtkhash/poc-sandbox/blob/day85/products/sns/web/src/components/forms.tsx) の投稿とログイン・登録の「送る」を、`disabled` から `aria-disabled` にし、二重の送信は form の `onSubmit` で止めた（`guardSubmit`）。失敗の文は常に置いた `role="alert"`、途中と「投稿しました」は常に置いた `role="status"` に入れる。[step5.mjs](step5.mjs) で、Server Action の POST を 1.5 秒遅らせ、「投稿する」で Enter を 3 回押した（[step5.txt](step5.txt)）。止めを外す口 `?lab-noguard` は、この測りのためだけに入れ、ステップ7で外した（今走らせると、どちらも 1 回）。

| | Server Action（= Go への POST） | 増えた投稿 | 送信中・後のフォーカス |
|---|---|---|---|
| 止めなし | 3 回 | 1 件 | 投稿する（`aria-disabled=true`） |
| 止めあり | 1 回 | 1 件 | 投稿する |

- `aria-disabled` はブラウザも React も止めない。押した分が React の順番待ちに入り、前が終わってから 3 回とも Go に届いた。投稿が 1 件なのは、3 回とも押した時点の FormData で、day81 の `Idempotency-Key` が同じだったから（鍵は成功の後に新しくなる）
- フォーカスはボタンに残り、ステップ2の body に落ちる問題は消えた。ログインでボタンを Enter で押した時もボタンに残った
- 「投稿しました」とログインの失敗の文は、ページを開いた時からあった同じ節に入った。読み上げの割り込みそのものは、OS のアクセシビリティの許可がないので測っていない
- 空の `role="status"` を `display: none` で隠すと、ツリーから消えて入れ物を置く意味がなくなるので、空のまま置いた

## ステップ6: 拡大と小さい画面

[step6.mjs](step6.mjs) で、320×640（1280px を 400% に拡大したのと同じ CSS の幅）と 1280×800 で、ログイン・ホーム・プロフィール・設定の `scrollWidth`・はみ出した要素・24px 未満の押す所を測った（[step6.txt](step6.txt)・[step6-after.txt](step6-after.txt)）。

| 320px | 直す前 | 直した後 |
|---|---|---|
| 横にはみ出す画面 | 0 / 4 | 0 / 4 |
| ナビ | 「知らせ」が 1 文字ずつ 3 段、「承認待ち」「ログアウト」が 2 段、「SNS@d85a」がくっつく（[画像](step6-home-320.png)。直した後に、足した CSS を打ち消して撮り直した物） | 3 段に折り返し、語は崩れない（[画像](step6-home-320-after.png)） |
| 24px 未満 | 「設定」21×51、設定のチェックボックス 13×13 | なし（チェックボックスは包んだ label の行で測る） |
| 帯の高さ | — | 110px（1280px は 51px のまま） |

- はみ出さなかったのは、日本語がどの文字の間でも改行できるから。flex の項目が 1 文字の幅まで縮み、はみ出す代わりに縦に折れた。`scrollWidth` の判定では 1.4.10 を満たすが、崩れは画面を見て初めて分かった
- 帯とナビに `flex-wrap: wrap`、ナビの語に `white-space: nowrap` を足した（[globals.css](https://github.com/mtkhash/poc-sandbox/blob/day85/products/sns/web/src/app/globals.css)）。ハンバーガーメニューにすると開閉のボタンの `aria-expanded`・フォーカス・Esc を自分で書くことになるので、折り返しにした
- axe の `target-size` は、13×13 のチェックボックスを「周りに 24px の空きがある」例外で通していた
- ステップ5で常に置いた `role="status"` の段落の既定の margin が、空でも「投稿する」の上に余白を作っていたので、`.live p { margin: 0 }` にした

## ステップ7: まとめ

`?lab-noguard` を外して作り直し、axe（8 画面 × 明暗）が違反・要確認とも 0 のままなのを確かめた。

**確かめ方ごとに見つかったもの**（A〜J はステップ1の 10 個、＋は途中で見つかった物）

| 確かめ方 | 見つかった | 見つからなかった |
|---|---|---|
| axe（違反） | B・C・H・I | A・D・E・F・G・J、暗いバッジ、狭い幅の崩れ |
| axe（要確認） | 暗い表示のバッジ（1 文字の数字） | — |
| キーボードだけ | 投稿の後に body へ落ちる、本文へ飛ぶ口がない | — |
| ツリー | B（名前は Choose Files）・C・D・E・F、エラーが名前と説明で 2 回 | ♥ の読み方、知らせの割り込み |
| 狭い幅を画面で見る | ナビが 1 文字ずつ縦に崩れる | `scrollWidth` だけでは見えない |

| | メリット | デメリット |
|---|---|---|
| 自動の検査（axe） | 1 画面 1 秒、CI に入る | 名前の有無までで、意味・結び付き・知らせは見ない。状態（暗い表示・知らせ・エラー）を作らないと走らない。短い文字は要確認に回る |
| ツリーを取る | 名前・説明・状態を値で比べられる、スクリプトにできる | 実際の読み上げの言葉と時機は分からない |
| キーボード・画面で見る | 迷子・崩れが一目で分かる | 状態と幅ごとに人の手間 |

## 後片付け

SNS のコンテナを止めた（`docker compose --profile web stop`）。利用者 d85a・d85b と投稿は手元の DB に残る。`node_modules` と `.state.json` は消した。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 自動の検査で見つかる範囲 | 10 個のうち 4 個（WCAG の違反では 3 個）。placeholder だけの欄・同じ色のリンクは通り、名前の意味・エラーの結び付き・知らせは見ない。暗い表示や知らせのバッジは、その状態で走らせないと出ない |
| スクリーンリーダーで SNS を操作する | VoiceOver は OS の設定が要るので、読む元のツリーで確かめた。知らせの未読の数・いいねの対象・エラーが届かず、直した後は「知らせ 未読 2 件」「いいね 2」、エラーは説明として読まれる形になった |
| キーボードだけで SNS を操作する | 投稿・いいねまで操作でき、枠も全部見えた。送信中の `disabled` でフォーカスが body に落ちるのを、`aria-disabled` と onSubmit の止めにした |
| WCAG（AA）の水準 | コントラスト（1.4.3）・ラベル（3.3.2・4.1.2）・リフロー（1.4.10）・押す所の大きさ（2.5.8）を直した。リフローは日本語だと横にはみ出さず縦に崩れる |
