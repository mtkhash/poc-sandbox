# day50 ブランドサイト（スクロールの演出と View Transitions）

day48 の架空の茶のブランド「NAGI」を、数セクションのサイトにする。同じスクロールの演出を、CSS の scroll-driven animations（JS なし）と GSAP の ScrollTrigger（JS）で作り比べ、メインスレッドを止めた時に演出が止まるかを測る。一覧から詳細ページへの移り方を View Transitions で作る。使い捨ての実験なので `day050/` の中に置く。

## 進め方

1=準備（素の HTML/CSS のページ）、2=CSS の scroll-driven animations、3=GSAP の ScrollTrigger で同じ演出、4=メインスレッドを止めて比べる、5=View Transitions（一覧 → 詳細）、6=まとめ

```sh
npm install && node serve.mjs   # http://localhost:8050/
HEADED=1 node measure.mjs       # LCP・CLS と、5秒間ホイールでスクロールした間の fps・long task・メインスレッドの仕事（IDLE=1 でスクロールしない）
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
