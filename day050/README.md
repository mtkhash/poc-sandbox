# day50 ブランドサイト（スクロールの演出と View Transitions）

day48 の架空の茶のブランド「NAGI」を、数セクションのサイトにする。同じスクロールの演出を、CSS の scroll-driven animations（JS なし）と GSAP の ScrollTrigger（JS）で作り比べ、メインスレッドを止めた時に演出が止まるかを測る。一覧から詳細ページへの移り方を View Transitions で作る。使い捨ての実験なので `day050/` の中に置く。

## まとめ

```
スクロールそのもの   : 合成スレッドが動かす。メインスレッドが止まっても続く
CSS（transform・opacity）: 進み具合も合成スレッドが計算し、止まってもスクロールと 1〜9px しかずれない
GSAP                : メインスレッドの rAF で書くので、常に1フレーム遅れ、止まると止まって解けると跳ぶ
```

| | CSS の scroll-driven animations | GSAP の ScrollTrigger | View Transitions（ページをまたぐ） |
|---|---|---|---|
| 読み込む JS | 0KB（HTML gzip +1KB） | gzip 46KB・実行 8ms | 0KB |
| 動かすスレッド | 合成（トレースで 11 個とも） | メイン（毎フレーム style を書く） | opacity は合成、名前付きの大きさの補間はメイン（`compositeFailed`） |
| 何もしない時の重さ（5秒） | スタイルの再計算 約 7ms | ＋スクリプト 約 20ms | |
| スクロールとのずれ | 1〜9px | 1フレーム分（16〜40px） | |
| 300ms 止めた時 | 1〜9px のまま | 最大 306〜322px、解けると跳ぶ | 名前付きの補間は止まる |
| LCP・CLS | 変わらない・0 | 変わらない・0 | 詳細の LCP が約 20ms 遅れる |
| reduced-motion | `@media` で自分で切る | `gsap.matchMedia()` で自分で切る | `@media` の中で `@view-transition` を書く |
| 気をつけること | `overflow: hidden` の中の `view()` は進まない（`clip` にする） | 動かす要素を trigger にすると、ずらした分だけ範囲が遅れる | 同じ名前が2つで遷移が飛ぶ。`*` で名前を消すと root も消える |
| 代わりに払うもの | Firefox など未対応のブラウザでは動かない（文字は見える） | JS の量と1フレームの遅れ | 名前の付け方（1ページに1つずつ） |

## 進め方

1=準備（素の HTML/CSS のページ）、2=CSS の scroll-driven animations、3=GSAP の ScrollTrigger で同じ演出、4=メインスレッドを止めて比べる、5=View Transitions（一覧 → 詳細）、6=まとめ

```sh
npm install && node serve.mjs   # http://localhost:8050/
HEADED=1 node measure.mjs       # LCP・CLS と、5秒間ホイールでスクロールした間の fps・long task・メインスレッドの仕事（IDLE=1 でスクロールしない）
URL=http://localhost:8050/css.html HEADED=1 node measure.mjs
node step2-check.mjs            # スクロール位置ごとの opacity と translateY（REDUCE=1 で動きを減らす設定）
node step2-composite.mjs        # 合成スレッドで動かせなかったアニメを探す（CONTROL=1 で left と transform の比べる用）
URL=http://localhost:8050/gsap.html node step2-check.mjs   # GSAP 版の値（measure.mjs・step2-composite.mjs も URL で同じように）
node step3-load.mjs             # 読み込みの時のスクリプトの実行時間と DOMContentLoaded
node step5-vt.mjs               # 一覧のカードを押して詳細へ。遷移の有無・長さ・アニメの中身・LCP（NONAME=1・DUP=1・REDUCE=1・TRACE=1・SHOT=img/step5.jpg）
URL=http://localhost:8050/gsap.html BLOCK=300 node step4-block.mjs   # 500ms ごとに 300ms 止めてスクロールし、画面のフレームからバーのずれを読む（SERIES=1 でフレームごと、WHEEL=1 で CDP のホイール）
```

## ステップ1 準備

JS も画像もない5つのセクションのページ（[index.html](index.html)）を作った。ヒーロー・理念・3種の茶のカード（ステップ5の詳細ページへのリンク）・産地（インラインの SVG）・フッター。茶の色は CSS のグラデーション。[measure.mjs](measure.mjs) は、1280×800 の実際の画面で 50ms ごとに 100px のホイールを 2.5 秒下・2.5 秒上に送り（約 2,550px スクロール）、その間の rAF の間隔と long task、CDP の `Performance.getMetrics` の差を取る。機械は day48 と同じ MacBook Air（M1・60Hz）。

| | 予想 | 結果 |
|---|---|---|
| HTML（CSS 込み） | 約 6KB・gzip 約 2KB | 3.8KB・gzip 1.8KB |
| LCP | `<h1>`・100ms 未満 | `<h1>`・88〜92ms（窓を開いた直後の1回は 696ms） |
| CLS | 0 | 0 |
| スクロール中の fps | 60 | 59.6〜60 |
| long task | 0 回 | 0 回（4回中1回だけ 1回） |
| メインスレッドの仕事（5秒） | ほぼ 0ms | 101〜159ms（スクロールしない時 68〜70ms） |

スクロール中もスタイルの再計算とレイアウトは 0ms で、メインスレッドの仕事は何もしない時より 5 秒で 30〜90ms 増えただけ（1秒に 6〜18ms）。何もしない時の約 70ms は計測用の rAF とブラウザ自身の仕事で、増えた分は送ったホイールの入力を受ける仕事。予想の「ほぼ 0」は外れたが、1フレームの持ち時間 16.7ms に対して 1秒あたりこの量なので、これがステップ2〜4の基準になる。ときどき出た 1 回の長いフレーム（最大 250ms）と long task は、窓を開いた直後のもので、スクロールの有無と関係なく出た。

## ステップ2 CSS の scroll-driven animations

[css.html](css.html) に、JS なしで5つの演出を付けた。動かすのは `transform` と `opacity` だけで、全部を `@media (prefers-reduced-motion: no-preference)` と `@supports (animation-timeline: view())` の中に入れた。

| 場所 | 演出 | 時計 |
|---|---|---|
| 上端 | 読んだ量のバー（`scaleX` 0→1） | `scroll(root)` |
| ヒーロー | 文字が薄くなって 30vh 上へ | ヒーローに付けた `view-timeline: --hero` の `exit` |
| 理念・カード | 40px 下から浮いて出る | `view()` の `entry` |
| 産地 | 3層の山を、奥ほど大きくずらす | `view()` の `cover` |

![カードが浮き終わったところ](img/step2.jpg)

スクロール位置ごとに値を読むと（`node step2-check.mjs`）、ヒーローの文字は scrollY 400 で opacity 0.50・-120px、800 で 0・-240px、1枚目のカードは 1200 で 0.53・19px と、進み具合の計算どおりだった。初め、産地の山はどの位置でも 0px だった。山の入れ物に付けた `overflow: hidden` がそこをスクロールの入れ物にし、`view()` がページではなく動かないその入れ物を見て、進み具合が 50% で止まっていた。はみ出しを切るだけの `overflow: clip` で直った。

| | 予想 | 結果（ステップ1） |
|---|---|---|
| 増えた大きさ | JS 0KB・CSS 約 1.5KB | JS 0KB・HTML 3.8KB → 6.4KB（gzip 1.8KB → 2.8KB） |
| スクロール中の fps | 60 | 60（60） |
| スタイルの再計算（5秒） | 数 ms | 6.8〜7.7ms（0ms） |
| レイアウト | 0ms | 0ms（0ms） |
| メインスレッドの仕事（5秒） | +10〜30ms | 151〜178ms（113〜154ms） |
| LCP・CLS | 90ms 前後・0 | 84〜128ms・0（92〜140ms・0） |
| reduced-motion | 全部止まり、文字は見える | アニメ 0 個、全部 opacity 1・0px |

メインスレッドの仕事は、同じ時に交互に測ったステップ1との差で +5〜+40ms。ステップ1の回ごとのばらつき（113〜154ms）と同じくらいで、はっきり増えたのはスタイルの再計算の 7ms だけだった。11個のアニメが合成スレッドで動いているかは、Chrome のトレースの `Animation` の記録で見た（`node step2-composite.mjs`）。比べる用に `left` を動かすと `compositeFailed: 8224`・`unsupported: left` が付き、`transform` には何も付かない。css.html の 11 個にはどれにも付かなかったので、全部が合成スレッドで動いている。

## ステップ3 GSAP の ScrollTrigger で同じ演出

[gsap.html](gsap.html) と [gsap.js](gsap.js) で、ステップ2と同じ5つの演出を GSAP 3.15.0 の ScrollTrigger で作った。範囲は CSS の `animation-range` に合わせ（`entry` = `start: 'top bottom', end: 'bottom bottom'` など）、`scrub: true`・`ease: 'none'`。スクリプトは `defer` で、動きを減らす設定では `gsap.matchMedia()` で何もしない。

| | 予想（ステップ2） | 結果（ステップ2） |
|---|---|---|
| 読み込む JS | gzip 約 45KB（0KB） | gsap 28KB＋ScrollTrigger 18KB（gzip）。圧縮前 117KB |
| 読み込みの時のスクリプト | （予想していない） | 8ms。DOMContentLoaded 5ms → 24ms |
| スクロール中の fps | 60（60） | 57〜60（60） |
| スクリプト（5秒） | +30〜60ms（約 10ms） | 28〜30ms（9〜10ms）＝ +19〜21ms |
| スタイルの再計算（5秒） | 15〜30ms（約 7ms） | 6.7〜7.7ms（8.1〜8.8ms） |
| レイアウト（スクロール中） | 0ms（0ms） | 0ms（0ms） |
| LCP・CLS | 変わらない・0 | 76〜96ms・0（108〜136ms・0） |
| トレースの `Animation` | 0 個（11 個） | 0 個（11 個） |
| reduced-motion | | 全部 opacity 1・0px |

スクロール位置ごとの値は、1か所を除いて CSS 版と同じだった。違ったのは、scrollY 1200 の1枚目のカード（CSS 0.53・19px、GSAP 0.41・23px）。ScrollTrigger は始まりの位置を 1061 と測っていて、これはカードのレイアウト上の位置 1821 に、GSAP 自身が `from` で付けた 40px を足した値（1821 + 40 − 800）。CSS の `view()` は transform を除いたレイアウトの位置で測るので、計算どおり 0.534 になる。GSAP で、動かす要素そのものを trigger にすると、範囲がずらした分だけ遅れる。

スクロール中に増えたのはスクリプトの約 20ms（1秒に 4ms、1フレームに 0.07ms）だけで、スタイルの再計算は CSS 版と同じくらいだった。インラインの style を毎フレーム 11 個書いても、その再計算は CSS 版が毎フレーム進み具合を反映する分と変わらなかった。予想より小さく、何もしない時には差は 1フレームの持ち時間の 0.4% にとどまる。違いが出るのは、メインスレッドが詰まった時（ステップ4）。窓を開いた直後の1回だけ、最大 233ms の長いフレームがあった（ステップ1と同じ）。

## ステップ4 メインスレッドを止めて比べる

[step4-block.mjs](step4-block.mjs) は、ページに次の2つを差し込み（ページのファイルは変えない）、CDP の screencast で画面に出たフレームを PNG で受け取る。

- 500ms ごとに 300ms、メインスレッドを空回りさせる `setInterval`
- 左端の、ページの上からの位置を色で書いた帯（R でページ全体、G で 256px ごと）

各フレームで、画面の 400 行目の帯の色からスクロール位置、上端の行から読んだ量のバーの長さを読む。バーの長さと、スクロール位置から計算した長さとの差を「ずれ」と呼ぶ。メインスレッドが止まっている間は JS で値を読めないので、絵から読んだ。帯から読んだ位置は、端で 2,553px に対して 2,556〜2,562px だった。

入力の送り方で結果が変わった。Playwright の `mouse.wheel` は、止めている間は返ってこない（返事が最大 316ms 待たされた）。CDP の `Input.dispatchMouseEvent` のホイールを待たずに送っても同じで、止めている間はフレームが1枚も出ず、溜まったホイールが止めが解けた後にまとめて効いた（スクロールが 1100 → 1600 に一度に跳ぶ）。この道は止まった時の画面を作れない。macOS の `CGEvent` で OS からスクロールを送る道は、アクセシビリティの許可がなく、イベントが捨てられた。Chrome の Telemetry がスクロールの滑らかさを測るのに使う `Input.synthesizeScrollGesture`（ブラウザの中でジェスチャーを作り、普通の入力と同じ道に流す）では、止めている間もフレームが出てスクロールが続いた。以下はこれで 2,000px/s・2,400px 下へスクロールした結果（約 1.2 秒。headless と実際の画面で各 1〜3 回）。

| | 予想 CSS | 結果 CSS | 予想 GSAP | 結果 GSAP |
|---|---|---|---|---|
| 止めている間もスクロールするか | する | する | する | する |
| 画面のフレーム | | 54〜57fps | | 56〜58fps |
| ずれの最大（止めない） | | 1〜9px | | 18〜40px |
| ずれの最大（止める） | 数 px | 1〜9px（1回だけ 1フレーム 63px） | 約 300px | 306〜322px |
| 50px を超えたフレーム（止める） | ほぼ 0% | 0〜1% | 約 60% | 39〜42% |
| ページの中の rAF | 約 25fps | 30〜33fps | 約 25fps | 31〜33fps |
| long task | 10 回（5秒） | 3〜4 回（1.2秒） | 10 回（5秒） | 3〜4 回（1.2秒） |

GSAP 版のフレームごとの値（止める回の一部）:

| 時刻 | スクロール位置 | バー | ずれ |
|---|---|---|---|
| 555ms | 862 | 414 | -18 |
| 605ms | 961 | 449 | -33（止め始め） |
| 738ms | 1232 | 449 | -169 |
| 872ms | 1504 | 449 | -305 |
| 905ms | 1572 | 771 | -17（止めが解けて跳ぶ） |

止めている約 300ms の間、GSAP のバーは 449px のまま止まり、スクロールは約 610px 進んだ。止めが解けると、次のフレームで 465 → 771px に跳んだ。CSS 版は同じ間もフレームごとにスクロールに合っていた。50px を超えた割合が予想の 60% より低いのは、止め始めから、ずれが 50px に届くまでの約 80ms を含めていたため。

予想していなかったのは、止めていない時も GSAP は毎フレーム 16〜18px（スクロール1フレーム分の約 33px）遅れていたこと。合成スレッドがスクロールをすぐ絵にし、GSAP はその後のメインスレッドの rAF で値を書くので、常に1フレーム前の位置の絵になる。50ms ごとに 100px のホイール（headless では一度に動く）では、毎回1フレームだけ 50px ずれた。

## ステップ5 View Transitions（一覧 → 詳細）

詳細ページを3枚（[tea/sencha.html](tea/sencha.html) など、見た目は [tea/tea.css](tea/tea.css)）作り、一覧の css.html と詳細の両方に `@view-transition { navigation: auto; }` を、`@media (prefers-reduced-motion: no-preference)` の中に書いた。カードの色の四角と詳細の大きな色の四角に、同じ `view-transition-name: tea-sencha` などを付けた。[step5-vt.mjs](step5-vt.mjs) は、旧ページの `pageswap` と新ページの `pagereveal` で遷移の有無を受け、`viewTransition.ready` で `document.getAnimations()` を読む。

![遷移の途中（125ms で止めた）](img/step5.jpg)

| | 予想 | 結果 |
|---|---|---|
| 遷移の長さ | 250ms | アニメは全部 250ms。`pagereveal` から `finished` まで 258〜263ms |
| 名前を付けた色の四角 | 一覧の位置から詳細の位置へ伸びる | `::view-transition-group(tea-sencha)` が `width`・`height`・`transform` を補間。125ms で幅 325 → 1089px（約 8 割） |
| 押していないカード | （予想していない） | 焙じ茶・抹茶も名前があるので別にスナップショットを撮られ、旧だけが薄れて消えた |
| 名前なし（`body *` の名前を消す） | 全体のクロスフェードだけ | `root` の group・old・new だけ（5個のアニメ） |
| 同じ名前が2つ | 遷移は飛ばされ、ページは移る | `Unexpected duplicate view-transition-name: tea-sencha` が出て、新ページの `viewTransition` は null |
| 合成 | root の opacity は合成、group の width/height に `compositeFailed` | opacity の fade は合成。名前付きの group は `compositeFailed: 8192`・`width,height`。`mix-blend-mode` と root の group は別の番号の 131072 |
| 詳細ページの LCP | 遷移では遅れない（100ms 前後） | `<h1>`・遷移あり 52〜60ms、reduced-motion で遷移なし 28〜40ms |
| reduced-motion | 自分で切る必要がある | `@media` の中に書いたので、旧ページの `pageswap` から遷移なし |

125ms で約 8 割まで進んでいるのは、既定のイージング `ease` が前半に速く進むため。名前なしを試した時、初めは `*` で名前を消し、遷移が 11ms で終わってアニメが 0 個になった。ブラウザの既定の `:root { view-transition-name: root }` まで消えたためで、全体のクロスフェードも `root` という名前の1つの要素として扱われている。名前付きの group は、大きさの補間が合成できないので、ステップ4と同じくメインスレッドが詰まると止まる。LCP は遷移ありの方が 20ms ほど遅かった。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 同じ演出を CSS と GSAP で作れるか | 作れた。範囲を `animation-range` と `start`/`end` で合わせ、値は1か所（GSAP の trigger のずれ）を除いて一致 |
| 読み込む JS の量と LCP・CLS | CSS 0KB・GSAP gzip 46KB。LCP は `<h1>` で 76〜140ms のまま、CLS はどれも 0 |
| スクロール中のフレームレート | どれも 60fps。差はスクリプト 5秒で約 20ms だけ |
| メインスレッドを止めた時に演出が止まるか | CSS は止まらない（ずれ 1〜9px）。GSAP は止まり、最大 306〜322px ずれた |
| 一覧から詳細へ View Transitions で移れるか | 移れた。250ms、名前付きの四角が伸びる。大きさの補間は合成で動かない |
| `prefers-reduced-motion` | 3つとも自動では切れず、`@media`・`gsap.matchMedia()` で切ると止まった |

## 後片付け

`serve.mjs`（8050）を止めた。`node_modules` は git に入れていない。ステップ4の計測で差し込んだ空回りと色の帯は、ページのファイルには入れていない。
