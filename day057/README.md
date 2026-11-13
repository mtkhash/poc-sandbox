# day57: SNS: 負荷をかけて遅い所を探す

## ステータス

完了

SNS（[products/sns/](https://github.com/mtkhash/poc-sandbox/tree/day57/products/sns/)）に k6 で負荷をかけ、p95・p99 と pprof で遅い所を探す。bcrypt から argon2id へ移し、同時のハッシュを絞る（SNS の改善案「2段階の認証の残り」）。

## 進め方

1=準備（種のデータ・k6・Postman）、2=読む API を測る（膝・開いたモデル）、3=pprof で探して直す、4=ログインの負荷と巻き込まれ、5=argon2id への移行、6=同時のハッシュを絞る、7=まとめ。

```sh
brew install k6
cd products/sns && docker compose --profile web up -d
docker compose exec -T db psql -v ON_ERROR_STOP=1 -U app -d sns < ../../day057/lab/seed.sql   # 種（23 秒。何度流しても同じ）
cd ../../day057/lab && ln -sfn ../../day056/lab/node_modules node_modules   # Playwright は day56 のを使う
k6 run -e TARGET=go step1.js                                  # Go に直 GET /timeline
k6 run -e TARGET=edge -e COOKIE="$(node cookie.mjs)" step1.js # edge 経由 GET /（SSR）
(cd ../../products/sns && LOGIN_NAME_BURST=100000 LOGIN_IP_BURST=100000 docker compose --profile web up -d)   # 200 人分ログインするので緩める
bash step2.sh                                                 # 段ごとに k6・docker stats・pg_stat_activity（記録は out2/）
k6 run -q -e MODE=closed -e VUS=50 step2.js                   # 1 段だけ（MODE=open -e RATE=2000 も）
(cd ../../products/sns && LAB_PPROF=1 docker compose --profile web up -d)   # Go の pprof を 127.0.0.1:6060 に
(sleep 4; curl -so out3/cpu.pb.gz 'http://127.0.0.1:6060/debug/pprof/profile?seconds=15') & k6 run -q -e MODE=closed -e VUS=20 step2.js; wait
bash pprof-cats.sh out3/cpu.pb.gz                             # 関数ごとの cum
k6 run -q step3-like.js                                       # いいねの PUT・DELETE（索引の前後）
bash step4.sh                                                 # ログインだけ・タイムラインに混ぜる（LAB_PPROF=1 とログインの上限を緩めて。記録は out4/）
k6 run -q -e LOGIN_RATE=50 -e TL_RATE=1000 step4.js           # 1 段だけ
k6 run -q -e MODE=one -e KIND=first -e FROM=1001 -e N=100 step5.js   # 1 VU（KIND=first|second|missing|wrong）
bash step5.sh migrate; bash step5.sh open "50 100 125 150 175"; bash step5.sh flood 200   # 全員を作り直す・上限・200 回/秒（2,560 MiB で止める）
PROBE="5 10" bash step6.sh login A2-nosem 200; python3 gclass.py out6/g5-A2-nosem.txt   # 負荷中の goroutine を止まっている所ごとに
bash step6-all.sh                                             # 絞らない・N=4・N=8、mem_limit 512m、タイムラインと混ぜる、GOMEMLIMIT（約 10 分）
```

## ステップ1: 準備

[seed.sql](lab/seed.sql) で load0001〜load2000（パスワードは全員同じ、bcrypt のハッシュを1つ使い回す）、1人10件の投稿（30 日に散らし、`uuidv7(-t)` で id の時刻を created_at にそろえる）、1人50フォロー、いいね（1投稿あたり平均2）を入れた。入れた後は users 2,493・posts 20,254・follows 100,047・likes 40,323。

[step1.js](lab/step1.js)（k6）は最初の 2 秒を warmup の scenario として捨て、10 秒を数える。1 VU、load0001 で、2 回流した。

| 経路 | 予想 | 結果（p50・p95・p99、RPS） |
|---|---|---|
| Go に直 `GET /timeline` | p50 数 ms・p95 10ms 以内 | 2.3〜2.4ms・2.8〜2.9ms・3.6〜3.8ms、391〜410 |
| edge → BFF の `GET /`（SSR、57 KB） | p50 40ms 前後 | **14.1〜14.8ms**・18.8〜19.9ms・23〜27ms、70 |
| Postman（`collection run`、3,000 回） | k6 と ±20% 以内 | 平均 **7ms**（最小 3・最大 61）、53 |

edge は予想の約 1/3 で、Go に直の約 6 倍。40ms は day56 の SSE の応答のヘッダーまでの時間を使った予想で、画面の SSR とは別の処理だった。流している間、web のログに `Next.js encountered the unstable value Math.random() while prerendering`（Route "/"）が 5 分で 1,632 件出た（応答は全部 200）。

Postman は `postman login` の後も、`performance run` に手元の JSON を渡すと、読んだ直後に `error while parsing createbBy`（`PERFORMANCE_TEST_FAILED`）で止まった（使い方の例はどれもクラウドのコレクションの ID）。代わりに `postman collection run`（1 本ずつ順に回す）で同じ `GET /timeline` を 3,000 回流した。`--output`（1 回ずつの記録）は Enterprise のチームだけなので、p95 などは出ず、平均だけを比べた。k6 も同じ 1 分（`-e DURATION=60s`）に揃えると、24,725 回・398/秒・p50 2.28ms・p99 3.52ms で、10 秒の時と同じ。Postman は応答の平均が k6 の約 3 倍、1 回の繰り返しは約 19ms（57 秒 ÷ 3,000）で、応答の 7ms の外に約 12ms かかっていた。コレクションは [postman/](lab/postman/)。

タイムラインの SQL（`EXPLAIN (ANALYZE, BUFFERS)`、Go と同じ PREPARE）は実行 2.1ms。posts は `posts_pkey` を新しい順に読み、`author_id = 自分 OR フォロー先（ハッシュ）` で 178 行中 157 行を捨てて 21 行。実行の大半（1.4ms）は「自分がいいねしたか」の EXISTS で、`likes` を **Seq Scan**（40,323 行を読んで 13 行）していた。likes の索引は `(post_id, user_id)` だけで、user_id が先頭の索引がない。likes が増えるほど、タイムラインの1回ごとに読む行が増える。

## ステップ2: 読む API を測る

[step2.js](lab/step2.js) で Go に直の `GET /timeline` を、VU ごとに別の利用者（load0001〜）で叩いた。各段 20 秒、最初の 3 秒は捨てる。[step2.sh](lab/step2.sh) は、負荷中に `docker stats` と `pg_stat_activity`（sns_social の接続）も取る。失敗はどの段も 0。

閉じたモデル（VU を固定）:

| VU | RPS | p50 | p95 | p99 | api の CPU | db の CPU |
|---|---|---|---|---|---|---|
| 1 | 404 | 2.3ms | 3.0 | 3.9 | 17% | 65% |
| 5 | 1,504 | 3.0 | 4.5 | 5.8 | 94% | 301% |
| 10 | 1,762 | 5.2 | 8.6 | 11.5 | 121% | 397% |
| 20 | **1,867** | 10.1 | 15.7 | 20.3 | 125% | 450% |
| 50 | 1,814 | 26.4 | 35.9 | 47.4 | 119% | 459% |
| 100 | 1,788 | 54.3 | 68.1 | 84.9 | 122% | 464% |
| 200 | 1,744 | 111.0 | 137.7 | 165.1 | 125% | 467% |

開いたモデル（`constant-arrival-rate`、maxVUs 400）:

| 毎秒 | 実際の RPS | p50 | p95 | p99 | dropped |
|---|---|---|---|---|---|
| 500 | 500 | 2.5ms | 4.2 | 9.4 | 0 |
| 1,000 | 1,000 | 2.6 | 9.2 | 31.1 | 0 |
| 1,500 | 1,500 | 3.5 | 17.0 | 36.1 | 0 |
| 1,750 | 1,740 | 99.3 | 233.9 | 247.5 | 168 |
| 2,000 | 1,670 | 235.2 | 270.5 | 285.4 | 5,605 |
| 3,000 | 1,669 | 236.9 | 262.7 | 302.7 | 22,633 |
| 6,000 | 1,661 | 237.3 | 266.8 | 308.5 | 73,766 |

| 予想 | 結果 |
|---|---|
| 膝は 10〜20 VU・2,000〜3,000 回/秒 | 10〜20 VU は当たり。上限は **1,867 回/秒** |
| 200 VU で p50 約 80ms、p99 はその 1.5〜2 倍 | p50 111ms（200 ÷ 1,744 ≈ 115ms でリトルの法則どおり）、p99 は 1.49 倍 |
| CPU を一番使うのは db | 当たり。db は約 465%（8 コア中 4.7）で頭打ち、api 約 120%、k6 約 65% |
| 開いた 1,000 回/秒で p99 10ms 未満 | p99 31ms（p95 は 9ms）。上限の半分強でも、しっぽは伸びた |
| 開いた 4,000 回/秒で p99 が秒の単位 | 0.3 秒で止まった。上限を超えた段は、どれも p50 230〜240ms |

上限を外したのは、1 回の db の CPU を「SQL の実行 2.1ms」で見積もった所。実際は 4.65 コア ÷ 1,800 回/秒 ≈ 2.6ms で、SQL を受け取る・計画する・返す分が乗る。接続は pgxpool の既定の最大 8 本まで開き、同時に active なのは 4〜7 本で、db の CPU は 8 コアを使い切っていない。開いたモデルで上限を超えた段の p50 が 235ms でそろったのは、k6 の maxVUs（400）が溜まる数の上限になり、400 ÷ 約 1,700 回/秒 ≈ 235ms で止まったため。dropped（送れなかった分）が、本当なら溜まって遅れる分で、本物の利用者に上限はないので、遅れは時間とともに伸び続ける。

## ステップ3: pprof で探して直す

足したもの: Go の pprof の口（[pprof.go](https://github.com/mtkhash/poc-sandbox/blob/day57/products/sns/api/pprof.go)。`LAB_PPROF=1` の時だけ、別のリスナー :6060 に自前の mux で開く）と、索引 `likes (user_id, post_id)`（[015_likes_user.sql](https://github.com/mtkhash/poc-sandbox/blob/day57/products/sns/db/migrations/015_likes_user.sql)）。pg_stat_statements は `shared_preload_libraries` に入っていないので使っていない。

タイムラインの SQL（[explain.sql](lab/explain.sql)）: 実行 2.1ms → **0.43〜0.46ms**。「自分がいいねしたか」が Seq Scan（40,323 行を読んで 13 行、1.30ms）から `likes_user` の Index Only Scan（13 行、0.008ms）になった。posts の読み方は同じ。

Go の CPU（20 VU の間に 15 秒、cum%。前後でほぼ同じ形）:

| 所 | cum% |
|---|---|
| syscall.Write（応答を書く） | 16% |
| 仕様での検査（kin-openapi の ValidateRequest） | 15〜17%。うち検査器を作る（`newJSONSchemaValidator`）が 13.7% |
| タイムラインの SQL（pgx） | 19〜20% |
| 応答の JSON | 14% |
| トークンの世代の確認（checkNotRevoked、account の DB） | 11% |
| GC・mallocgc | 8〜10%・9% |

閉じたモデル（索引の前 → 後）:

| VU | RPS | p50 | p95 | p99 |
|---|---|---|---|---|
| 1 | 404 → 670 | 2.26 → 1.33ms | 3.04 → 1.88 | 3.92 → 2.78 |
| 10 | 1,762 → 2,752 | 5.19 → 3.29 | 8.59 → 5.71 | 11.5 → 7.7 |
| 20 | 1,867 → 3,167 | 10.1 → 5.8 | 15.7 → 10.0 | 20.3 → 13.7 |
| 50 | 1,814 → **3,193** | 26.4 → **14.9** | 35.9 → 21.3 | 47.4 → 30.3 |
| 200 | 1,744 → 3,038 | 111 → 62.5 | 138 → 87.7 | 165 → 112 |

上限での CPU は db 約 465% → 約 355%（頭打ちでなくなった）、api 約 120% → 約 160%、k6 約 65% → 90〜99%。開いたモデル（後）は 2,000 回/秒まで dropped 0（p99 43〜55ms、1回目だけ 380ms）、3,000 回/秒以上は実際 2,620〜2,800 で頭打ち。いいねの書き込み（[step3-like.js](lab/step3-like.js)、1 VU）は PUT の p50 1.22〜1.28ms・DELETE 0.92〜0.96ms で、索引の前後で差が出なかった。

| 予想 | 結果 |
|---|---|
| Go の上位は pgx・JSON・net/http で、1つが半分を超えない | 半分を超えるものはない。予想になかった仕様での検査（リクエストごとに検査器を作る 13.7%）とトークンの世代の確認 11% が入った |
| SQL の実行 2.1ms → 0.7ms 前後 | 0.43〜0.46ms |
| 上限 1,867 → 約 3,500 回/秒、4,000 に届かない | 3,193 回/秒（閉じた）、2,800 前後（開いた） |
| 50 VU の p50 26ms → 14ms 前後 | 14.9ms |

pprof は、db を待つ時間を数えないので、詰まりの db は写らなかった。直す所は EXPLAIN で見つけ、pprof では Go の中の無駄（リクエストのたびに作る仕様の検査器）が見つかった。索引の後は、db・api・k6 のどれも頭打ちでないまま 3,200 回/秒で止まった。

## ステップ4: ログインの負荷と巻き込まれ

[step4.js](lab/step4.js) で、ログイン（`POST /tokens`、load0001〜を順に）とタイムラインを別々の scenario にし、開いたモデルで流した。失敗（200 以外）は 0。

ログインだけ:

| 毎秒 | 実際 | p50 | p99 | api の CPU |
|---|---|---|---|---|
| 25 | 25 | 67.5ms | 78.3 | 168% |
| 50 | 50 | 70.1 | 95.9 | 349% |
| 75 | 75 | 82.0 | 134.0 | 589% |
| 100 | **93** | 1,754 | 2,448 | 780% |
| 150 | 91 | 4,339 | 4,567 | 794% |

タイムラインを毎秒 1,000 回流しながら、ログインを足す:

| ログイン/秒 | TL の実際 | TL p50 | TL p99 | ログイン p50 | api | db | k6 |
|---|---|---|---|---|---|---|---|
| 0 | 1,000 | 1.5ms | 8.5 | — | 41% | 77% | 27% |
| 25 | 1,000 | 2.0 | 31.2 | 74.8 | 236% | 96% | 35% |
| 50 | 996 | **14.4** | **147.9** | 134.6 | 509% | 175% | 48% |
| 100 | **373** | 1,071 | 1,592 | 4,394 | 699% | 83% | 23% |
| 150 | 287 | 1,438 | 2,590 | 5,169 | 715% | 55% | 17% |

ログインが毎秒 100 回の段の pprof では、CPU の 94.5% が bcrypt（`blowfish.encryptBlock`）、タイムラインは 1.4%。trace（`go tool trace -pprof=sched`）の待ちの 36% は `asyncPreempt2`（bcrypt が約 10ms で席を外され、戻るのを待った分）。refresh_tokens は 14,576 行増えた。

| 予想 | 結果 |
|---|---|
| ログインだけの上限 約 100 回/秒、api 750% 前後 | 93 回/秒（day38 と同じ）、780〜794% |
| ログイン 50 回で TL の p50 2ms・p99 40ms 前後 | p50 14.4ms・p99 148ms。p50 2.0ms・p99 31ms は 25 回の段 |
| 100〜150 回でログインの p50 数百 ms、TL の p50 10ms 超・p99 100ms 以上 | ログインの p50 4.4〜5.2 秒、TL の p50 1.1〜1.4 秒、TL の実際は 287〜373 回/秒 |

50 回の段の外れは、api だけを見て「CPU の半分が空く」と考えた所。同じ VM の 8 コアを、api 509%・db 175%・k6 48% で約 7.3 コア使っていて、空きはほぼなかった（db はログインの SQL の分で 96% → 175%）。100 回以上の段でタイムラインの実際が 373 に落ちたのは、k6 の 400 VU が全部 1 秒ほど待たされ、400 ÷ 1.07 秒 ≈ 373 しか送れなかったため（ステップ2と同じ、道具の上限）。ログインの上限を超えた所から、別の API のタイムラインの p50 が 1.5ms から 1.1 秒（約 700 倍）になった。

## ステップ5: argon2id への移行

[password.go](https://github.com/mtkhash/poc-sandbox/blob/day57/products/sns/api/internal/account/internal/adapter/password/password.go) の Hash を argon2id（m=19456 KiB, t=2, p=1、塩 16 バイト、出力 32 バイト）にし、PHC の文字列 `$argon2id$v=19$m=19456,t=2,p=1$塩$鍵` で置く。Check はハッシュの先頭（`$2a$`・`$2b$`・`$2y$` か `$argon2id$`）で照らし方を選び、通った人のハッシュが bcrypt か設定の違う argon2id なら、その場で作り直す。UPDATE は `WHERE id = $1 AND password_hash = $2`（照合に使った値のままの時だけ。同時のログインやパスワードの変更で、古い値から作った物を上書きしない）。失敗はログだけで、ログインは通す。いない名前・パスワードのない人の dummyHash も argon2id にした。照合は adapter の中なので、作り直しも adapter に置き、core の口は変えていない（ログインのほか、本人確認の照合でも作り直す）。

1 VU（各 100 回、1人1回ずつ）:

| 場合 | 予想 | p50 | p95 |
|---|---|---|---|
| bcrypt の人の初回（照合＋作り直し＋UPDATE） | 約 90ms | 91.3ms | 99.5 |
| 同じ人の2回目 | 25〜30ms | 26.9 | 30.6 |
| いない名前 | 約 25ms | 26.0 | 29.2 |
| 違うパスワード | — | 25.9 | 29.1 |

2,000 人を 8 VU で1回ずつログインさせると 35 秒（約 57 回/秒、p50 140ms）で全員が `$argon2id$` になった。その後のログインだけ（開いたモデル、失敗は 0）:

| 毎秒 | 実際 | p50 | p99 | api の CPU | api のメモリ（中央値・最大） |
|---|---|---|---|---|---|
| 50 | 50 | 29.5ms | 45.5 | 151% | 128・131 MiB |
| 100 | 100 | 33.7 | 64.1 | 354% | 182・206 |
| 125 | 125 | 42.6 | 252.1 | 556% | 287・793 |
| 150 | **138.8** | 1,410 | 2,135 | 752% | 611・758 |
| 175 | 135.0 | 2,943 | 3,152 | 749% | 598・796 |
| 200 | 125.5 | 3,094 | 3,551 | 650〜800% | 最大 **1,413**（始まって 2 秒）、その後 520〜1,030 |

200 回/秒でも OOM はなかった（OOMKilled=false、再起動 0）。負荷を止めた後も api のメモリは 630〜780 MiB のままだった。

| 予想 | 結果 |
|---|---|
| ログインの上限 93 → 約 160 回/秒 | 138.8 回/秒（1.5 倍） |
| 100 回/秒でメモリ 100 MiB 前後 | 中央値 182・最大 206 MiB |
| 200 回/秒で GiB の単位、OOM するかも | 最大 1.4 GiB、OOM はしない |

上限の外れは、day38 の 168 回/秒がハッシュだけを 8 本で回した値で、ログインの SQL・refresh_tokens の INSERT・JWT の署名の分と、db（17%）と k6 が同じ 8 コアを使う分を入れていなかった所。200 回/秒で溜まっていたログインは、k6 の上限の 400 本近く（p50 3 秒 × 125 回/秒 ≈ 390）で、全部が argon2id を同時に計算していれば 19 MiB × 390 ≈ 7.4 GiB になる。実際は最大 1.4 GiB（約 70 本分）で、残りがどこで待っていたかはステップ6で goroutine のプロファイルを見て確かめる。

## ステップ6: 同時のハッシュを絞る

まず絞らないまま毎秒 200 回のログインを流し、`/debug/pprof/goroutine` を止まっている所ごとに数えた（[gclass.py](lab/gclass.py)。argon2 は 1 回で goroutine を 2 つ使うので、本数は半分）:

| 止まっている所 | 5 秒 | 10 秒 |
|---|---|---|
| account の DB の接続待ち（ハッシュの後: 2段目の有無・セッションの INSERT・世代） | 332 | 297 |
| 同（ハッシュの前: 名前で引く） | 99 | 86 |
| argon2 の計算中 | 24 | 19 |
| 処理中の接続の裏の読み込み・次のリクエストを待つ | 589 | 747 |

計算中のハッシュは 10〜12 本だけで、ログインの大半は account の接続 8 本を待っていた（1 回のログインで SQL を 4 回以上引く）。ステップ5 のメモリ（最大 1.4 GiB）は計算中の分（約 230 MiB）より大きく、残りは計算を終えたハッシュの、まだ回収されていない分になる。

足したもの: [password.go](https://github.com/mtkhash/poc-sandbox/blob/day57/products/sns/api/internal/account/internal/adapter/password/password.go) の札（容量 N の channel）。照合・dummyHash・Hash は札を取ってから回し、`PASSWORD_HASH_WAIT`（既定 1s）と ctx の短い方より待つと `ErrBusy` → **503・`Retry-After: 1`**（problem+json）。いない名前も同じ札を通す（503 で登録の有無が分からないように）。作り直しは札が空いている時だけ。N は `PASSWORD_HASH_CONCURRENCY`、既定は `max(1, GOMAXPROCS/2)`（8 コアで 4。半分をほかの API に残す）。Hash の口には ctx がないので、待ちの上限だけで待つ。openapi.yaml の、ハッシュを回す 8 つの操作（createUser・createToken など）に 503 を足した（外向けの v1・v2 は変わらない）。実験用に compose の `API_MEM_LIMIT`（`mem_limit`、既定 0 = 上限なし）と `API_GOMEMLIMIT`。

ログインだけ毎秒 200 回（各 17 秒）:

| | 成功/秒 | 503 | 成功の p99 | 503 の p50 | api のメモリ 最大 | api の CPU |
|---|---|---|---|---|---|---|
| 絞らない | 131.7 | 0 | 3,549ms | — | 1,221 MiB | 764% |
| N=4・1s | 126.7 | 1,137（35%） | **1,054** | 1,003 | **228** | 449% |
| N=8・1s | 131.1 | 1,046 | 1,173 | 1,022 | 454 | 724% |

`API_MEM_LIMIT=512m` では、絞らない方は負荷を始めて約 2 秒で **OOMKilled**（ExitCode 137、以後の 3,400 本は全部接続できない）、N=4 は落ちずに最大 229 MiB。タイムライン毎秒 1,000 回に混ぜると:

| | TL の実際 | TL p50 | TL p99 | ログインの成功/秒 |
|---|---|---|---|---|
| 絞らない | 344 | 1,257ms | 2,163 | 94 |
| N=4 | **1,000** | **7.7** | **56.5** | 87 |

`GOMEMLIMIT=256MiB` は、N=4 では付けなくても約 210 MiB なので、差が出なかった。

| 予想 | 結果 |
|---|---|
| 待っていたのは account の DB の接続待ちが大半 | 当たり。ただし 3/4 はハッシュの後の SQL |
| N=4 で成功 約 130 回/秒・超えた分は 503・成功の p99 1 秒強 | 126.7 回/秒・35% が 503・1,054ms |
| メモリ 200 MiB 以下 | 最大 228 MiB |
| 512m で絞らないと OOM、絞れば落ちない | 当たり |
| 混ぜた時の TL の p99 50ms 以下 | 56.5ms（絞らないと 2,163ms） |

503 は待ちの上限の 1 秒を待ち切ってから返すので、断るのも 1 秒かかる。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| Go に直と edge 経由の差 | 1 VU の p50 で 2.3ms と 14ms |
| k6 と Postman で数字が揃うか | Postman の performance は手元の JSON で流せず、`collection run` は平均 7ms・53 回/秒（k6 は 2.3ms・398 回/秒） |
| どこで膝が来るか | 20 VU・1,867 回/秒。db の CPU で頭打ち |
| 閉じたモデルと開いたモデルの違い | 開いたモデルは上限の半分（1,000 回/秒）でも p99 が 31ms。上限を超えた遅れは、k6 の maxVUs で 235ms に止まって見えた |
| pprof で遅い所が分かるか | db の待ちは写らない。直したのは EXPLAIN で見つけた likes の Seq Scan（2.1 → 0.45ms、上限 1,867 → 3,193 回/秒）。pprof では仕様の検査器を毎回作る 13.7% |
| ログインがほかの API を巻き込むか | bcrypt で毎秒 50 回混ぜるとタイムラインの p99 が 8.5 → 148ms、上限を超えると p50 が約 700 倍 |
| argon2id への移行 | 初回 91ms・2回目 27ms・いない名前 26ms。ログインの上限 93 → 139 回/秒 |
| 同時のハッシュを絞ると | N=4 でメモリ 1,221 → 228 MiB、512m の上限で落ちない、混ぜたタイムラインの p99 2,163 → 56ms |

## 後片付け

種の load0001〜load2000 は `DELETE FROM users WHERE name ~ '^load[0-9]{4}$'` で消した（投稿・フォロー・いいね・トークン・知らせは ON DELETE CASCADE で消え、users 493・posts 254 に戻った）。索引 `likes_user` と、全員のパスワードのハッシュの形の変化（ログインした既存の利用者は argon2id）は残る。ログインの上限・pprof・N・メモリの上限は既定に戻した。
