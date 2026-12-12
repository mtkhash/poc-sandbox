# day80: ブランドサイト（3D とシェーダー）

day48・day50 の架空の茶のブランド「NAGI」のヒーローに、3D の茶碗・シェーダーの背景・文字の演出を足し、作り方ごとに JS の量・最初の絵まで・fps・メインスレッドを止めた時・読まれ方を比べる。使い捨ての実験なので `day080/` の中に置く。

## ステータス

進行中

## 進め方

1=準備と 3D（素の HTML・Three.js・R3F）、2=シェーダー（CPU の Canvas と GLSL）、3=重さ（画素の数・CPU を遅くする・メインスレッドを止める）、4=文字の演出（可変フォント・SplitText・SVG）、5=Lenis と Motion、6=まとめ

```sh
cd day080 && npm install && ./build.sh   # ページごとに別々にビルドし、JS の生・gzip・brotli の大きさを出す
node serve.mjs                           # dist/ を gzip で返す（http://localhost:8080/three/three.html など）
URL=http://localhost:8080/three/three.html RUNS=10 [NET=4g] [CPU=4] node measure.mjs   # FCP・LCP・最初の絵・fps（1回目は捨てる）
```

機械は day48・day50 と同じ MacBook Air（M1・60Hz）。fps は実際の画面の Chrome で測る（WebGL は ANGLE の Metal で M1 の GPU が描く）。

## ステップ1: 準備と 3D

ヒーロー（ブランド名・一文・ボタンは HTML の文字）の後ろに茶碗を置いた3つのページを作った。茶碗は断面の 12 点を `LatheGeometry` で回した形（96 分割）に、光を2つ。

![Three.js 版](img/step1.jpg)

| ページ | 茶碗 | JS |
|---|---|---|
| [index.html](index.html) | CSS のグラデーション | なし |
| [three.html](three.html)・[src/three.js](src/three.js) | Three.js を名前で取り込む | Vite で束ねる |
| [r3f.html](r3f.html)・[src/r3f.jsx](src/r3f.jsx) | 同じ物を R3F の JSX で | 同上 |

最初は3ページを1回でビルドし、three が共有の束に入ってページごとの量が分からなかったので、[build.sh](build.sh) でページごとに別々にビルドした。

**JS の量**（KB）:

| | 生 | gzip | brotli |
|---|---|---|---|
| Three.js 素 | 532 | 130 | 107 |
| R3F | 1,138 | 306 | 236 |

R3F は **2.36 倍**（予想 1.3〜1.6 倍・Claude 1.7 倍）。内訳を一時的なページで測ると（gzip）、three を丸ごと取り込むと 184KB（名前で取り込むと 130KB）、react-dom 68KB、残り約 54KB が R3F 自身と付属（自前の React の reconciler・zustand など）。R3F は JSX の `<latheGeometry>` を three の名前空間から引くので three が丸ごと入り（+54KB）、React の reconciler は react-dom と R3F の2つが運ばれる。React の分だけを見積もった予想は、three の削り落としが効かなくなる分を見落としていた。

**読み込み**（10回の中央値。ms。最初の絵は canvas に1回目を描き終えた時刻）:

| | 回線 | FCP・LCP | スクリプトの開始 | 最初の絵 | fps |
|---|---|---|---|---|---|
| 素の HTML | 手元 | 76〜108 | — | — | 60 |
| Three.js | 手元 | 72〜104 | 23〜65 | 68〜97 | 60 |
| R3F | 手元 | 68〜80 | 59〜70 | 152〜163 | 60 |
| 素の HTML | 遅い 4G | 404 | — | — | 60 |
| Three.js | 遅い 4G | 396 | 992 | 1,045 | 60 |
| R3F | 遅い 4G | 388 | 1,920 | 2,017 | 60 |

遅い 4G は往復 150ms・下り 1.6Mbps（Lighthouse の値）。手元の LCP の幅は、順番を変えて3回ずつ流した中央値の幅で、どれが速いかは回ごとに入れ替わった。

- **LCP はどれも同じ**（予想「少し遅れる」・Claude「変わらない」）。LCP は `<h1>` で、canvas は対象にならない。遅い回線では、文字が 400ms で出た後、JS が届くまで canvas は空のまま（three は 1.0 秒、R3F は 2.0 秒）。払った JS の差は LCP ではなく「**茶碗が出るまで**」に出た
- 手元の回線では、スクリプトが最初の描画より前に走ることがある。最初の5回では1回、WebGL の立ち上げの 267ms の長いタスクが最初の描画を押し、LCP が 368ms になった（`type="module"` は HTML を待つが、最初の描画は待たない）。回線が遅いと JS の到着が描画より後になるので、この押しは起きない
- 手元でも R3F の最初の絵は three より約 90ms 遅い。React の起動と、three を丸ごと解析する分
