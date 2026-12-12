# day80: ブランドサイト（3D とシェーダー）

day48・day50 の架空の茶のブランド「NAGI」のヒーローに、3D の茶碗・シェーダーの背景・文字の演出を足し、作り方ごとに JS の量・最初の絵まで・fps・メインスレッドを止めた時・読まれ方を比べる。使い捨ての実験なので `day080/` の中に置く。

## ステータス

完了

## まとめ

```
JS の量   : 素の WebGL 1.3KB ＜ Lenis 6.6KB ＜ Motion 29KB ＜ Three.js 130KB ＜ R3F 306KB。three は使う部品が少なくても 130KB 前後から減らない
読み込み  : LCP は canvas を見ないので、3D を足しても文字の LCP は同じ。払った JS は「絵が出るまで」に出る
毎フレーム: CPU で画素を計算するのは全画面では無理（1.9fps）。GPU の重さは画素の数 × 1画素の重さで、fps にしか出ない
止まるか  : メインで描く・書く物は止まる。OffscreenCanvas の WebGL・WAAPI に渡った Motion・普通のスクロールは止まらない
読まれ方  : 文字を割ると、自前は "N A G I"、SplitText の既定は段落が空になる
```

| | 静止画・CSS（day50） | 素の WebGL（シェーダー） | Three.js | R3F |
|---|---|---|---|---|
| 読み込む JS（gzip） | 0 | 1.3KB | 130KB（シェーダー1枚でも 129KB） | 306KB（three 丸ごと 184 ＋ React 68 ＋ R3F 54） |
| LCP（文字） | 76〜108ms | 同じ | 同じ（スクリプトが描画より先に走ると押されることがある） | 同じ |
| 絵が出るまで（遅い 4G） | すぐ | すぐ | 1.0 秒 | 2.0 秒 |
| 毎フレームの JS | 0 | 0.1ms 未満 | 0.2ms | three と同じくらい（計測込みで約 0.7ms） |
| 遅い CPU（6倍） | — | — | 60fps・最初の絵 260ms | 60fps・483ms |
| 画素を増やすと | — | 1画素が重いと落ちる（dpr 3・24 段で 38fps）。小さく描いて引き伸ばすと戻る | 同じ | 同じ |
| メインが止まった時 | transform・opacity は動く | メインで描けば止まる、OffscreenCanvas なら動く | 同じ | 同じ |
| reduced-motion | `@media` で自分で | 自分で止める | 自分で止める | 自分で止める |
| 向く条件 | 情報のページ・浮き出し | 背景の揺らぎ・色の演出 | 形・光・カメラが要る 3D | React のサイトに 3D を足す |
| 代わりに払うもの | 触って応える表現はできない | 形を作るのは大変 | 使わない仕組みも 100KB 以上運ぶ | three の削り落としを失い、React を運ぶ |

| 文字・スクロールの演出 | 毎フレーム | メインが止まった時 | 払うもの |
|---|---|---|---|
| 可変フォントの太さ | スタイル・レイアウト（1.5ms）・描画 | 止まる | 幅が変わる分のレイアウト |
| SVG の線（`stroke-dashoffset`） | スタイル・描画 | 止まる | |
| 文字を割る（自前・SplitText） | 割り方による | 割り方による | 読まれ方（"N A G I"・空の段落・2重の innerText） |
| Lenis | メインが位置を書く | 止まる（入力は溜まる） | 約 1.1 秒の余韻。reduced-motion では滑らかさを切る |
| Motion の `animate` | `transform` にまとめられれば 0 | まとめられれば動く | 書き方で JS に落ちる。reduced-motion を見ない |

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

## ステップ3: 重さ（画素の数・CPU を遅くする・メインスレッドを止める）

```sh
DPR=3 URL='http://localhost:8080/shader-gl/shader-gl.html?oct=24[&scale=0.5]' node measure.mjs   # noise の段の数・小さく描いて引き伸ばす
CPU=6 URL=http://localhost:8080/three/three.html node measure.mjs                                 # CPU を 6 倍遅く
BLOCK=300 URL=http://localhost:8080/shader-worker/shader-worker.html node block.mjs              # 500ms ごとに 300ms 止めて、画面に出た絵を数える
```

**画素の数 × 1画素の重さ**（素の WebGL の揺らぎ。fps。各2回。段は1段ごとに倍の細かさで重ねる [glslOct](src/ripple.js)）:

| noise の段 | dpr 1（100 万画素） | dpr 2（410 万） | dpr 3（920 万） |
|---|---|---|---|
| 3 | 60 | 60 | 60 |
| 24 | 60 | 60 | **38** |
| 96 | 60 | **25** | **13** |

- 落ちたのは dpr 3・24 段から（予想「dpr 3 だけ落ちる」・Claude も同じ）。落ちた3つは、どれも1秒に約 100 億回の noise（920 万 × 24 × 38 ＝ 84 億、410 万 × 96 × 25 ＝ 98 億、920 万 × 96 × 13 ＝ 115 億）で、M1 の GPU の上限がここ。fps は「画素の数 × 段」に反比例する
- その間も JS の1フレームの仕事は 0.1ms 未満で、メインスレッドは1秒に 8〜28ms しか働いていない。GPU が詰まると rAF が間引かれるだけで、`performance.now()` にも long task にも出ず、fps にしか出ない
- dpr 3・24 段を、画素を 1/2（`scale=0.5`、画素は 1/4）・1/3 で描いて CSS で引き伸ばすと 60fps に戻った。揺らぎのような柔らかい絵は、解像度を落としても見た目がほぼ変わらない

**CPU を 6 倍遅く**（ステップ1の茶碗。各3回の中央値）:

| | fps（等倍 → 6倍） | メインの仕事 ms/秒（等倍 → 6倍） | 最初の絵 ms（等倍 → 6倍） |
|---|---|---|---|
| Three.js | 60 → 60 | 41 → 36 | 106 → 260 |
| R3F | 60 → 60 | 45 → 40 | 186 → 483 |

- どちらも 60fps のまま（予想・Claude とも同じ）。1フレームの JS は約 0.7ms（計測の rAF を含む）で、6 倍でも持ち時間に収まる。R3F も毎フレーム React を通らず、`useFrame` の関数を呼ぶだけ。遅い CPU で差が出たのは最初の絵（JS の解析と React の起動）の方
- 6 倍の three で LCP が 304ms になった。小さな three のスクリプトは最初の描画より先に走り、WebGL の立ち上げが描画を押した。大きな R3F は解析が長く、走り出しが最初の描画の後（278ms）になったので押さなかった（112ms）

**メインスレッドを止めた時**（画面に出て、前と違う絵の数。3秒・3回）:

| | 止めない | 500ms ごとに 300ms 止める | 最長の間隔 |
|---|---|---|---|
| 素の WebGL（メインの rAF） | 55〜60fps | 33fps、止めている間 0〜6 枚 | 283ms |
| Three.js の茶碗（メインの rAF） | 60fps | 32〜33fps、止めている間 1〜5 枚 | 283〜300ms |
| OffscreenCanvas（Worker の rAF） | 60fps | **60fps** | **19ms** |

止めている間の数枚は区間の端のもの。Worker の版は、止めている間も画面の絵が変わり続けた（予想「Worker 版もカクつく」・Claude「Worker 版だけ動く」）。Worker の rAF と描画はメインスレッドを通らず、描いた絵は合成スレッドへ直に届く。day50 の CSS の演出と同じ側に移せる。代わりに Worker からは DOM に触れないので、マウスの位置・スクロール・画面の大きさの変化は、メインからメッセージで送ることになる（メインが止まっている間は、その送りも止まる）。

## ステップ4: 文字の演出（可変フォント・SplitText・SVG）

[text.html](text.html)（[src/text.css](src/text.css)・[src/text.js](src/text.js)）に、可変フォントの見出し（Fraunces。`@fontsource-variable` で手元に置く。latin の woff2 は 36.6KB）・割った文字の浮き出し・SVG の茶葉の線を置き、クエリで切り替えた。測るのは [text-check.mjs](text-check.mjs)。

```sh
ANIM=wght|scale node text-check.mjs   # 2秒のスタイルの再計算・レイアウト・描画の回数（SVG=1 で線の演出）
MODE=ax SPLIT=naive|gsap|gsap-sr node text-check.mjs   # アクセシビリティツリーでの名前
MODE=cls RUNS=3 node text-check.mjs   # 遅い 4G でフォントが差し替わる時の CLS（FIT=1 で Georgia との幅の比）
```

**動かす値ごとのメインスレッドの仕事**（2秒・60fps で 120 フレーム）:

| 動かす値 | スタイルの再計算 | レイアウト | 描画 |
|---|---|---|---|
| なし | 0 | 0 | 0 |
| 見出しの太さ（`font-variation-settings` の `wght`） | 120 回・22.6ms | **120 回・181.7ms** | 240 回 |
| 見出しの大きさ（`transform: scale`） | 0 | 0 | 0 |
| SVG の線（`stroke-dashoffset`） | 120 回・10.8ms | 0 | 240 回 |

- 太さは毎フレームレイアウトまでやり直した（予想「スタイルと描画だけ」・Claude「レイアウトまで毎回」）。太さで字の幅が変わるので、見出しの幅を測り直し、中央寄せの位置も計算し直す。1回 1.5ms で、持ち時間の 9%。`scale` はメインの仕事が 0 で、合成スレッドが動かす（day50 と同じ）
- SVG の線はレイアウトはしないが、毎フレームスタイルと描画をやり直す。どちらも合成スレッドに渡らないので、ステップ3のメインの版と同じく、メインが止まると止まる側

**割った文字の読まれ方**（Chrome のアクセシビリティツリー）:

| 割り方 | 見出しの名前 | 一文 | `innerText` |
|---|---|---|---|
| 割らない | "NAGI" | 風のない日の、静かな一杯。 | "NAGI" |
| 自前（inline-block の span） | **"N A G I"** | **風 の な い 日 の 、…** | "NAGI" |
| GSAP の SplitText（既定） | "NAGI" | **空（名前なし）** | "NAGI" |
| SplitText ＋ 読ませる文字を見えない形で1つ | "NAGI" | 風のない日の、静かな一杯。 | "NAGI\nNAGI" |

- 自前で割ると、Chrome は inline-block の境目ごとに空白を入れて名前を作った（予想「NAGI のまま」・Claude「空白入り」）。スクリーンリーダーは1字ずつ読む。`innerText` は空白なし
- SplitText は既定で、割った元の要素に `aria-label` を付け、割った文字に `aria-hidden` を付ける。見出しでは効くが、**段落（`<p>`）では `aria-label` が使えない属性なので無視され**、中身も隠れて空の段落になった。`aria: 'hidden'` は割った文字ではなく元の要素ごと隠すので、`aria: 'none'` で割って文字に自分で `aria-hidden` を付け、読ませる用の文字を見えない形で足すと直った。代わりに `innerText`（コピーや検索エンジンが読む文字に近い）には同じ文字が2回入る

**フォントの差し替えと CLS**（遅い 4G・3回）: フォントは 701〜712ms に届き、差し替えで見出しの文字が1回ずれて CLS **0.0004**（予想・Claude とも「0.1 未満」）。LCP は代わりのフォントで描いた 400〜408ms のまま。字間 0.3em の「NAGI」は、Fraunces と Georgia で幅が 480.9px と 480.4px（比 100.1%）とほぼ同じで、`size-adjust` で寄せる余地がなかった。中央寄せで高さも行の高さで決まるので、ほかの要素は動かない。

## ステップ5: Lenis と Motion

```sh
SCROLL=1 BLOCK=0|300 URL='http://localhost:8080/lenis/lenis.html?lenis=0|1' node block.mjs   # 2,000px/s で 2,400px スクロールしながら止める
BLOCK=300 URL='http://localhost:8080/motion/motion.html?mode=x|transform|mixed' node block.mjs
```

JS（gzip）は Lenis 6.6KB、Motion の `animate` 29.3KB（GSAP は day50 で 46KB）。

**Lenis**（[lenis.html](lenis.html)・[src/lenis.js](src/lenis.js)。動く物のない長いページ。day50 と同じ `Input.synthesizeScrollGesture` で約 1.2 秒の身振り）:

| | 止めている間に出た絵（300ms × 約2回） | 身振りが終わってから止まるまで | 最後の位置 |
|---|---|---|---|
| 普通のスクロール | **31 枚**（進み続けた） | -49〜-1ms（すぐ止まる） | 2,400 |
| Lenis（lerp 0.1） | 2 枚（区間の端。止まった） | **1,017〜1,166ms** | 2,400 |

- 普通のスクロールだけ進んだ（予想・Claude とも同じ）。Lenis はホイールの入力を JS で受けて既定の動きを止め、位置もメインの rAF で書くので、day50 の「止まらない側」から GSAP と同じ「止まる側」に移る。止めている間の入力は溜まり、解けた後に効いて、最後の位置は同じ 2,400 になった
- 身振りが終わってから約 1.1 秒滑り続けた（予想 100〜500ms・Claude 500ms 以上）。毎フレーム残りの 1 割ずつ近づくので、残りは 0.9 倍ずつにしか減らず、0.5px 未満になるまで約 60 フレームかかる。この余韻が「滑らかさ」の正体で、同時に「指を止めてもページが止まらない」でもある

**Motion**（[motion.html](motion.html)・[src/motion.js](src/motion.js)。四角を 1 秒で左右に動かし続ける。各2回）:

| 書き方 | ブラウザのアニメ（WAAPI） | 止めている間に出た絵 | 最長の間隔 |
|---|---|---|---|
| `x: [0, 600]` | `transform` のアニメ 1 つ | 80〜85 枚 | 18ms（1回目の1度だけ 167ms） |
| `transform: ['translateX(0px)', …]` | `transform` のアニメ 1 つ | 80〜85 枚 | 17〜18ms |
| `x` と `rotate` を別の長さで | 0 個（毎フレーム `style` を書く） | 1〜2 枚 | 300〜301ms |

- `x` でも動き続けた（予想「どちらも動く」・Claude「transform だけ」）。Motion 15 は、`x` だけを動かす時は `transform` のキーフレームに置き換えてブラウザのアニメに渡していた。合成スレッドで動くので、メインが止まっても続く
- `x` と `rotate` を別の長さ（1 秒と 1.7 秒）にすると、1つの `transform` のアニメにまとめられず、JS で毎フレーム `transform: translateX(…) rotate(…)` を書く形に落ち、止めている間は止まった。書き方からはどちらになるか見えないので、`document.getAnimations()` で確かめる

## 確かめたいこと（着手前に書いたもの）と結果

IDEAS.md の「比べる観点」と、各ステップの予想。

| 確かめたいこと | 結果 |
|---|---|
| R3F の JS は Three.js 素の何倍か（予想 1.3〜1.6 倍・Claude 1.7 倍） | 2.36 倍。three の削り落としを失う分（+54KB）を見落としていた（ステップ1） |
| 3D を足すと LCP は遅れるか（予想 少し遅れる・Claude 変わらない） | 変わらない。canvas は LCP の対象外で、差は絵が出るまで（1.0 秒・2.0 秒）に出た（ステップ1） |
| CPU で画素を計算すると何 fps か（予想 30〜60・Claude 5 未満） | 1.9fps（1フレーム 516ms）（ステップ2） |
| Three.js の ShaderMaterial は素の WebGL の何倍か（予想 10〜30 倍・Claude 50 倍以上） | 97 倍（ステップ2） |
| 画素の数で fps が落ちるか・スマホ（CPU 6 倍）のフレームレート | dpr 3・24 段から落ちる。CPU 6 倍でも茶碗は 60fps（ステップ3） |
| メインを止めた時に 3D は動くか（予想 Worker もカクつく・Claude Worker だけ動く） | OffscreenCanvas の Worker だけ 60fps のまま（ステップ3） |
| 文字の演出は重いか・読まれるか | 太さはレイアウトまで毎フレーム。割った文字は "N A G I" か空の段落（ステップ4） |
| Lenis・Motion はメインが止まると止まるか | Lenis は止まる、Motion は transform にまとめられる時だけ動く（ステップ5） |
| `prefers-reduced-motion` | 3D・シェーダーは自分で止める。Motion の `animate` は設定を見ずに動き続け、Lenis は滑らかさを切った（身振りの後 1,048ms → 49ms） |

## 片付け

手元のサーバー（`node serve.mjs`）を止めた。`dist/` と `node_modules/` は `.gitignore` に入れてある。
