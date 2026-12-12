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

## ステップ2: シェーダー（CPU の Canvas と GLSL）

背景の「茶の水面の揺らぎ」（3段の value noise。1画素に hash 12 回）を全画面（1280×800・dpr 2 で 2560×1600 ＝ 410 万画素）に敷き、同じ式を3通りで描いた（式は [src/ripple.js](src/ripple.js)）。

| ページ | 描き方 | JS（gzip） | fps | 1フレームの JS の仕事 |
|---|---|---|---|---|
| [shader-cpu](src/shader-cpu.js) | Canvas 2D の `ImageData` に JS で1画素ずつ | 1.0KB | **1.9** | 約 516ms（毎フレームが long task） |
| [shader-gl](src/shader-gl.js) | 素の WebGL2。全画面の三角形1枚と uniform 2つ | 1.3KB | 60 | 0.1ms 未満 |
| [shader-three](src/shader-three.js) | 同じ GLSL を Three.js の `ShaderMaterial` に | 128.6KB | 60 | 0.2ms |

各3回。1フレームの仕事は `performance.now()` の差で、刻みが 0.1ms なので素の WebGL は 0 と出た。

- **CPU は 1.9fps**（予想 30〜60fps・Claude 5fps 未満）。1画素 0.13µs × 410 万画素 ＝ 516ms で、持ち時間 16.7ms の 31 倍。GPU は同じ式を全画素で同時に解くので、JS の側は「三角形を1枚描け」の1回の命令（draw call）と時刻を渡すだけになる。JS が速くなっても、順に解く限り画素の数 × 単価から逃げられない
- CPU の版は、最初のフレームの 558ms の長いタスクが最初の描画より先に走った回があり、LCP が 636ms になった（3回中1回）。それ以外の時間も、メインスレッドが 0.5 秒ずつ埋まるので、ボタンを押しても次のフレームまで応えない
- **Three.js は素の WebGL の 97 倍**（予想 10〜30 倍・Claude 50 倍以上）。使う部品は `ShaderMaterial`・平面・正射影のカメラだけでも 128.6KB で、ステップ1の茶碗（130KB）とほぼ同じ。重いのは `WebGLRenderer` で、組み込みの材質の GLSL の部品や光・影の仕組みを、使うかどうかに関わらず抱えている。three の削り落としで落ちるのは形や材質の一部だけ
