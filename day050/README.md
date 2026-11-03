# day50 ブランドサイト（スクロールの演出と View Transitions）

day48 の架空の茶のブランド「NAGI」を、数セクションのサイトにする。同じスクロールの演出を、CSS の scroll-driven animations（JS なし）と GSAP の ScrollTrigger（JS）で作り比べ、メインスレッドを止めた時に演出が止まるかを測る。一覧から詳細ページへの移り方を View Transitions で作る。使い捨ての実験なので `day050/` の中に置く。

## 進め方

1=準備（素の HTML/CSS のページ）、2=CSS の scroll-driven animations、3=GSAP の ScrollTrigger で同じ演出、4=メインスレッドを止めて比べる、5=View Transitions（一覧 → 詳細）、6=まとめ

```sh
npm install && node serve.mjs   # http://localhost:8050/
HEADED=1 node measure.mjs       # LCP・CLS と、5秒間ホイールでスクロールした間の fps・long task・メインスレッドの仕事（IDLE=1 でスクロールしない）
URL=http://localhost:8050/css.html HEADED=1 node measure.mjs
node step2-check.mjs            # スクロール位置ごとの opacity と translateY（REDUCE=1 で動きを減らす設定）
node step2-composite.mjs        # 合成スレッドで動かせなかったアニメを探す（CONTROL=1 で left と transform の比べる用）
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
