# day48 ジェネラティブアート（p5.js）

分散系が続いた後の気楽な回。p5.js で、架空のブランドのトップページに動く背景を置く。`setup`/`draw` のループ、`random()` と Perlin noise の違い、パーティクルの数とフレームレート、止めるべき時（`prefers-reduced-motion`・見えていないタブ）を確かめる。使い捨ての実験なので `day048/` の中に置く。

## 進め方

1=準備（p5.js と1枚のページ）、2=random と noise、3=パーティクルの数とフレームレート、4=フローフィールドで背景にする、5=重さと止め方（reduced-motion・タブ・高解像度の画面）、6=まとめ

```sh
npm install && node serve.mjs   # http://localhost:8048/
node measure.mjs                # 5秒間の fps と draw の平均時間（HEADED=1 で実際の画面）
node lcp.mjs                    # 遅い回線での LCP と setup の時刻
```

## ステップ1 準備

架空の茶のブランド「NAGI」の1枚のページ（[index.html](index.html)）に、p5.js 2.3.4 を npm で固定して読み、[sketch.js](sketch.js) で全画面のキャンバスに円を1つ動かした。文字は HTML のまま、キャンバスを `position: fixed` で後ろに敷いた。ただし p5.js の `createCanvas` は、ページに `<main>` があるとその中にキャンバスを入れる。文字を書いた `<main>` の中で、位置を指定したキャンバスが文字より前に塗られ、文字はページを閉じる一瞬しか見えなかった。専用の `<div id="bg">` を置き、`.parent('bg')` で入れて直した（ステップ4の前）。機械は MacBook Air（M1、内蔵の Retina 画面 2560×1600・60Hz）。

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

![1万個の点](img/step3.png)

| N | 予想 `draw`・fps | `circle()` | `POINTS` |
|---|---|---|---|
| 1,000 | 1.5ms・60 | 2.1ms・60 | 1.3ms・60 |
| 5,000 | 8ms・60 | 5.1ms・60 | 3.7ms・60 |
| 10,000 | 15ms・60 ぎりぎり | 8.7ms・60 | 4.7ms・60 |
| 20,000 | 30ms・30 | 18.7ms・47 | 7.3ms・60 |
| 50,000 | 75ms・13 | 47.4ms・19 | 16.3ms・59 |

1個あたりは `circle()` が約 0.9µs（予想 1.5µs）、`POINTS` が約 0.3µs。fps は `draw` が 16.7ms を超えたところから落ち、`circle()` で 60 を保てたのは 1万〜2万の間。`POINTS` は p5 の中で1つの `Path2D` に点ごとの短い線を足し、最後に1回だけ `stroke()` するので、Canvas への頼みが N 回から1回になる。それでも差が3倍にとどまったのは、`vertex()` ごとに p5 が頂点の物を作る手間が残るため。
