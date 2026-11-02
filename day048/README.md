# day48 ジェネラティブアート（p5.js）

分散系が続いた後の気楽な回。p5.js で、架空のブランドのトップページに動く背景を置く。`setup`/`draw` のループ、`random()` と Perlin noise の違い、パーティクルの数とフレームレート、止めるべき時（`prefers-reduced-motion`・見えていないタブ）を確かめる。使い捨ての実験なので `day048/` の中に置く。

## まとめ

```
重さ   : fps は画面の 60Hz で頭打ち。超えるかは draw が 16.7ms に収まるかで、数 × 1個の単価で決まる
単価   : circle() 0.9µs ＞ POINTS 0.3µs ＞ 3次元の noise 0.24µs。画素の数（pixelDensity）は効かなかった
止め方 : 隠れたタブはブラウザが止める。reduced-motion は自分で判定して止める
```

| 何を | 結果 | どうするか |
|---|---|---|
| 読み込み | p5.min.js は brotli で 234KB。LCP は HTML の `<h1>` で決まり、遅れたのは背景が出るまで | 文字は HTML に残し、キャンバスは後ろに敷く（`<main>` があると p5 がその中に入れて文字を覆うので、`.parent()` で別の入れ物に） |
| noise | 隣との差は random の 1/100、値の 8割が 0.3〜0.7 に寄る | 0.2〜0.8 を `map()` で広げ直す |
| 点の数 | `circle()` は 2万個で 47fps。`POINTS` は 5万個で 59fps | 1本の形にまとめて描く |
| 背景 | 5,000 個で `draw` 4ms、Chrome 全体で 1コアの 44〜47% | 重いのは noise と移動。軽くするなら点か noise の回数を減らす |
| 尾の跡 | 不透明度 20/255 で薄めると、背景色との差 6 で止まる | 残したくない時は時々塗りつぶす |
| 止め方 | 隠れたタブ・reduced-motion とも `draw` 0 回、何も動かない Chrome と同じ 7〜9% | reduced-motion は止まった1枚を見せる |

## 進め方

1=準備（p5.js と1枚のページ）、2=random と noise、3=パーティクルの数とフレームレート、4=フローフィールドで背景にする、5=重さと止め方（reduced-motion・タブ・高解像度の画面）、6=まとめ

```sh
npm install && node serve.mjs   # http://localhost:8048/
URL=http://localhost:8048/step1.html node measure.mjs   # 5秒間の fps と draw の平均時間（HEADED=1 で実際の画面）
node lcp.mjs                    # 遅い回線での LCP と setup の時刻
node step2-run.mjs              # random と noise
URL='http://localhost:8048/step3.html?n=20000&mode=points' HEADED=1 node measure.mjs   # 点の数と描き方
HEADED=1 node step4-run.mjs     # フローフィールドの重さと尾の跡
node step5-run.mjs && node step5-hidden.mjs   # 状態ごとの CPU
```

## ステップ1 準備

架空の茶のブランド「NAGI」の1枚のページ（[step1.html](step1.html)。ステップ4から [index.html](index.html) はフローフィールドの版）に、p5.js 2.3.4 を npm で固定して読み、[sketch.js](sketch.js) で全画面のキャンバスに円を1つ動かした。文字は HTML のまま、キャンバスを `position: fixed` で後ろに敷いた。ただし p5.js の `createCanvas` は、ページに `<main>` があるとその中にキャンバスを入れる。文字を書いた `<main>` の中で、位置を指定したキャンバスが文字より前に塗られ、文字はページを閉じる一瞬しか見えなかった。専用の `<div id="bg">` を置き、`.parent('bg')` で入れて直した（ステップ4の前）。機械は MacBook Air（M1、内蔵の Retina 画面 2560×1600・60Hz）。

| | 予想 | 結果 |
|---|---|---|
| fps | 120（ProMotion なら） | 60（headless も実際の画面も） |
| `draw` 1回の時間 | 1ms 未満 | 0.06ms（headless）・0.17ms（実際の画面） |
| p5.min.js の大きさ | 圧縮後 約 250KB | 圧縮前 991KB・gzip 284KB・brotli 234KB |
| LCP | p5.js の読み込みで遅れる | 遅れない。約 1.6Mbps で LCP（`H1`）224ms、`setup` は 5372ms |

fps は画面のリフレッシュレートで頭打ちになり、持ち時間 16.7ms のうち使ったのは 1% ほど。LCP は一番大きな要素の `<h1>` で決まり、キャンバスは中身が描かれても LCP の候補にならなかったので、p5.js の重さは「背景が出るまでの 5 秒」に出た。この 5 秒は `serve.mjs` が圧縮せずに 991KB を送ったためで、brotli なら約 1.2 秒になる計算。

## ステップ2 random と noise

[step2.js](step2.js) で、横に1ピクセルずつ `random()` と `noise(x * 0.01)` の線を引き（[img/step2.png](img/step2.png)）、散らばりは 100万回、速さは 500万回の平均で測った（`node step2-run.mjs`）。

![random と noise の線](img/step2.png)

| | 予想 | random | noise |
|---|---|---|---|
| 隣との差の平均 | 0.33 / 0.005 | 0.330 | 0.0033 |
| 0.3〜0.7 に入る割合 | 0.4 / 約 0.9 | 0.40 | 0.81 |
| 最小〜最大（5〜95%） | | 0〜1（0.05〜0.95） | 0.05〜0.90（0.23〜0.70） |
| 1回の時間 | noise が 10倍 | 37ns | 98ns |

noise は真ん中に寄るが、中央値は 0.46 で、9割ではなく8割だった。速さの差は 2.7倍にとどまった。`Math.random()` は 5ns で、`randomSeed` を付けた p5 の `random()` はその7倍かかっていたため、差が縮んだ。どちらも 100ns 以下なので、1フレームに1万回呼んでも 1ms ほど。

## ステップ3 パーティクルの数とフレームレート

[step3.js](step3.js) で N 個の点を毎フレーム動かして描いた（`step3.html?n=10000&mode=circle`）。1つずつ `circle()` で描く形と、全部を `beginShape(POINTS)` の1つの形にまとめる形を、実際の画面で5秒ずつ測った（`URL=... HEADED=1 node measure.mjs`）。

![1万個の点](img/step3.jpg)

| N | 予想 `draw`・fps | `circle()` | `POINTS` |
|---|---|---|---|
| 1,000 | 1.5ms・60 | 2.1ms・60 | 1.3ms・60 |
| 5,000 | 8ms・60 | 5.1ms・60 | 3.7ms・60 |
| 10,000 | 15ms・60 ぎりぎり | 8.7ms・60 | 4.7ms・60 |
| 20,000 | 30ms・30 | 18.7ms・47 | 7.3ms・60 |
| 50,000 | 75ms・13 | 47.4ms・19 | 16.3ms・59 |

1個あたりは `circle()` が約 0.9µs（予想 1.5µs）、`POINTS` が約 0.3µs。fps は `draw` が 16.7ms を超えたところから落ち、`circle()` で 60 を保てたのは 1万〜2万の間。`POINTS` は p5 の中で1つの `Path2D` に点ごとの短い線を足し、最後に1回だけ `stroke()` するので、Canvas への頼みが N 回から1回になる。それでも差が3倍にとどまったのは、`vertex()` ごとに p5 が頂点の物を作る手間が残るため。

## ステップ4 フローフィールドで背景にする

[flow.js](flow.js) で、点 5,000 個を `noise(x*0.003, y*0.003, t) × 4π` の向きに 1px ずつ進め、毎フレーム不透明度 20/255 の背景色を重ねて尾を引かせた。これをブランドのページ（[index.html](index.html)）の背景にした。[step4-run.mjs](step4-run.mjs) で実際の画面の fps を測り、その後に点を止めて 10 秒薄め続け、画面の全画素と背景色との差を数えた。

![フローフィールドの背景](img/step4.jpg)

| | 予想 | 結果 |
|---|---|---|
| 3次元の noise 1回 | 約 300ns | 235〜240ns（1次元の 2.4倍） |
| `draw`（うち noise と移動） | 約 4ms | 3.9〜4.0ms（2.6〜2.8ms） |
| fps | 60 | 60 |
| 10 秒薄めた後の背景色との差 | 約 6 で止まる | 最大 6。通った画素の全部が差 6 で止まった |

差が 6 で止まるのは、1回の薄めで減る量が「差 × 20/255」で、差が 6 だと 0.47 になり、整数に丸めると 0 になるため（差 7 なら 0.55 で 1 減る）。点が通った所は全部 `(20, 32, 37)` 前後の、背景より少し明るい色のまま残る。重さの半分以上は描画ではなく、点ごとの noise と移動だった。

## ステップ5 重さと止め方

[flow.js](flow.js) に、`prefers-reduced-motion: reduce` なら `setup` で 200 フレーム分を描いて `noLoop()` で止める処理と、`?density=1` を足した。状態ごとに 5 秒間、Playwright の Chromium の全プロセスの CPU 時間を `ps` で足した（[step5-run.mjs](step5-run.mjs)）。

| 状態 | 予想 CPU | CPU（1コアに対して） | `draw` / 5秒 |
|---|---|---|---|
| 普通（`pixelDensity` 2・キャンバス 2560×1600） | 約 30% | 44〜47% | 300〜305 |
| `pixelDensity` 1（1280×800） | 約 25% | 44〜45% | 305 |
| 隠れたタブ | 約 1% | 7〜9% | 0 |
| reduced-motion | 約 1% | 7% | 0（`setup` の中の 200 回だけ） |
| 何も動かない（`about:blank`） | | 7〜9% | |

止めた2つは、何も動かない Chrome と同じ所まで下がった。7〜9% は Chrome 自体が使っている分で、背景の分は 0 になった。`pixelDensity` 1 では、塗る画素が4分の1になっても `draw` は 4.03ms と 4.06ms で変わらなかった。重さは画素を塗る所ではなく、点ごとの noise と移動（JS）にあった。

隠れたタブは Playwright では測れなかった。Playwright は既定でページを別のウィンドウに開き、`--disable-renderer-backgrounding` などのフラグを外しても、新しいタブを CDP で前に出しても、ウィンドウを最小化しても、ページは `visible` のまま描き続けた。そこで [step5-hidden.mjs](step5-hidden.mjs) で Chromium を CDP なしで起動し、同じプロフィールで2つ目の URL を渡して同じウィンドウに新しいタブを開いた。ページからは毎秒 `sendBeacon` で `draw` の回数と `visibilityState` を送らせた。この方法では `hidden` になり、`draw` は 0 回になった。止めるためのコードは書いていない。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| fps は何で決まるか | 画面のリフレッシュレート（60Hz）。`draw` が 16.7ms を超えると数に反比例して落ちた |
| p5.js の重さは LCP に効くか | 効かない。LCP は `<h1>` の 224ms。遅い回線で背景が出るのが 5.4秒後になった |
| random と noise は何が違うか | 隣との差が 0.330 と 0.0033。noise は真ん中に寄り、1回 98ns で random の 2.7倍 |
| 何個まで 60fps で動くか | `circle()` で1万〜2万個、`POINTS` で5万個 |
| 背景にすると重いか | 5,000 個で `draw` 4ms・60fps。CPU は 1コアの 44〜47% |
| `pixelDensity` を下げると軽くなるか | ならない。`draw` も CPU も同じ |
| 止めるべき時に止まるか | 隠れたタブは何も書かずに止まり、reduced-motion は `noLoop()` で止めた。どちらも Chrome の地の 7〜9% まで下がった |

## 後片付け

`serve.mjs`（8048）を止めた。`node_modules` は git に入れていない。
