# day11: cron / バッチ処理（day6の期限切れリンクを定期削除する）

day6のURL短縮サービスに有効期限を足し、**期限切れのリンクを消すバッチ**を題材に、定期実行の仕組みとバッチの設計を押さえる。Linuxの `cron` → systemdタイマー → コンテナ → クラウドの定期実行の順に、同じバッチを載せ替えて比べる。day9の「出力を捨てると失敗も捨てる」がcronで一番起きやすいので、失敗や「そもそも走らなかった」ことに気づける形にするところまでやる。

## ステータス

完了（2026-10-04〜2026-10-11。4日に分けた）

## 進め方

- **時間を縮めて観察する**: 実行の間隔は1分、有効期限は数十秒〜数分のテストデータにして、手元で30分〜1時間動かせば、消えていく様子・多重起動・失敗まで見られる
- **止まっている間のことは、止めて確かめる**（cronは消える、`Persistent=true` は起動時に1回、など）
- クラウドの定期実行は「作って確かめて消す」まで（ステップ5）

## ステップ1: 題材の準備

| 決めたこと | 理由 |
|---|---|
| 期限切れは**404**（410にしない） | 410を返せるのは「期限切れ〜バッチが消すまで」だけで、消えた後は404になる。バッチが走ったかで応答が変わらないようにした |
| **期限切れの判定はAPIが行い**（`Resolve` で `expires_at > now()`）、バッチは掃除だけ | バッチが止まっても動作は正しいまま（行がたまるだけ） |
| 期限は `POST /api/links` の `expiresInSeconds`（1秒〜365日）。画面は変えない | テストデータをcurlで作れればよい。画面を変えるとday8のE2Eにも響く |
| スキーマは `db/migrations/001_init.sql`・`002_expires_at.sql` | ツールは入れず、何度流しても壊れない書き方（`IF NOT EXISTS`）で代わりにする |
| バッチは同じバイナリのサブコマンド `api cleanup` | apiは全部 `package main` なので、分けるとStoreを別のパッケージに切り出す必要がある。同じイメージなら `docker compose run --rm api cleanup` で済む |

- 中身は `DELETE FROM links WHERE expires_at <= now()`。0件でも1行ログを出す（`"deleted":0`。「走ったが何もなかった」と「走らなかった」を区別するため）
- 失敗は終了コードで返す（DBにつながらない → 1、不明なサブコマンド → 2）。cronやタイマーに失敗を伝える手段はこれだけ。接続を含めて1分の上限を付けた

確かめたこと:

- 期限5秒のリンクは、6秒後に404（行は一覧に残る）。cleanup で `deleted:1`、もう一度で `deleted:0`（冪等）。DBを止めると終了コード1
- **マイグレーションの前に新しいapiを入れると**、起動もヘルスチェックも通るのに、一覧と作成が全部500（`column "expires_at" does not exist`）。`/healthz` はDBに問い合わせないので、スキーマのずれに気づかない。「先にマイグレーション、後でコード」はデプロイの手順で守るしかない（列を足すだけなら、先に流しても古いapiは困らない）
- 期限の計算はAPIの時計、判定はDBの時計。判定とバッチを同じDBの時計にそろえたので、「リダイレクトされないのに消えない」ずれは起きない
- **手元で通ったテストがCIでだけ落ちた**: 期待値をPostgreSQLの精度（マイクロ秒）に切り詰めていたが、メモリ版はナノ秒のまま持つ。macOSは `time.Now()` がマイクロ秒単位なので手元では一致し、Linux（ナノ秒）でだけ落ちた。両方を切り詰めて比べた

## ステップ2: Linuxの `cron`

day9のsystemd入りUbuntu 26.04に、cron と day6の `api` を入れたイメージ（[linux/Dockerfile](linux/Dockerfile)）を、day6のComposeのネットワークにつないだ。

```bash
cd day011/linux
docker build -t day11-linux --build-context api=../../day006/api .
docker run -d --name day11-linux --privileged --cgroupns=host \
  -v /sys/fs/cgroup:/sys/fs/cgroup:rw --network day6_default day11-linux
```

### 手で動くのに、cronだと動かない

`~/.bashrc` に `DATABASE_URL` を書くと手では動くが、crontabに `* * * * * api cleanup` と書くと、syslogには次の2行しか残らなかった。**終了コードも原因も記録されない**。

```
CRON[186]: (app) CMD (api cleanup)
CRON[184]: (CRON) info (No MTA installed, discarding output)
```

cronはジョブの出力をメールで送ろうとし、メールの送信プログラム（MTA）がないので捨てていた。`>> cleanup.log 2>&1` でファイルに向けて、初めて `DATABASE_URL が未設定です` が見えた。cronのジョブは対話シェルではないので、`~/.bashrc` も `~/.profile` も読まれない（渡っていたのは `HOME`・`LOGNAME`・`PATH`・`SHELL`・`PWD` だけ）。

| crontabの行 | 結果 |
|---|---|
| 先頭に `DATABASE_URL=...` の行を置く | 動いた |
| `~/bin` に置いたスクリプト | `cleanup.sh: not found`（`~/bin` は `~/.profile` でだけPATHに足される） |
| `>> c-$(date +%F).log` | **ファイルができない**。crontabでは `%` が改行になり、コマンドがそこで切れる（`\%` と書く） |

- PATHは予想と違い、`/usr/local/bin` は見つかった。Ubuntuの `/etc/pam.d/cron` が `/etc/environment` を読むため。ディストリビューションで違うので、フルパスで書くか先頭で `PATH=` を書く
- カレントディレクトリはホーム、シェルは `/bin/sh`（dash。`[[ ]]` や `source` は使えない）

### 出力を捨てると、失敗も見えない

`>> cleanup.log 2>&1` と `> /dev/null 2>&1` の2つを毎分並べ、途中でDBを止めた。`/dev/null` の方は、**成功も失敗もsyslogの見た目がまったく同じ**だった（day9のlogrotateと同じ）。

テストデータ7件は全部消えたのに、`cleanup.log` で数えると3件だけだった。同じ時刻に走った `/dev/null` 側が先に消していた。**削除そのものは何度走っても壊れないが、「何件消したか」の記録は、同じ仕事を2つが取り合うとずれる**（→ ステップ6）。

### 止まっていた間の分は消える

cronを2分半止めると、その間の2回分は、起動した時にも後からも実行されず、**取りこぼした記録もどこにも残らない**（ログの時刻が飛ぶだけ）。削除なら次の回がまとめて片付けるが、「毎日0時の集計」だとその日が丸ごと抜ける。

`>> cleanup.log` はローテーションされないので増え続ける。cronは「走らせた」ことしか記録しないので、成否・終了コード・時間はジョブの側で残すしかない。

## ステップ3: systemdタイマー

同じコンテナで、同じ `api cleanup` を `.service` + `.timer` にした（[linux/systemd/](linux/systemd/)）。接続文字列は root だけが読めるファイルに置き、`EnvironmentFile=` で読む。

| cronでの問題 | systemdタイマー |
|---|---|
| `~/.bashrc` の環境変数が読まれない | 最初から `EnvironmentFile=` に書く |
| PATHがディストリビューションで違う | `ExecStart=` はシェルを通さず、フルパスで書く |
| `%` が改行になる | `%` は指定子（`%%` と書く）。シェルを通さないので `$(date ...)` も使えない |
| 出力はメール（なければ捨てる） | stdout・stderr は journald に入る |

- **毎分の予定なのに、0秒に走らない**: `AccuracySec=`（既定1分）の範囲で、ほかのタイマーとまとめて起こすために時刻をずらす。`AccuracySec=1s` で毎分ちょうどになった
- **失敗は3か所に残る**: アプリのログ（journald）・終了コード（`status=1/FAILURE`）・ユニットの状態（`systemctl --failed`）。ただし、アプリのERRORの行は journald では info のまま（day9と同じ）。失敗を拾うなら systemd 側（ユニットの状態・`Failed to start`）を見る
- **処理が間隔より長いと**（90秒かかるようにした）: `Type=oneshot` は終わるまで「起動中」なので、2つ同時には動かない。ただし、実行中に来た予定は捨てられず、前の回が終わった直後に実行された。結果として休みなく走り続けた（「重ならない」と「間隔が空く」は別）
- **`Persistent=true`**: コンテナを3分止めて起動すると、1秒後に1回だけ実行した（逃した3回分のうち1回）。最後に実行した時刻を、`/var/lib/systemd/timers/stamp-cleanup.timer` の更新時刻で覚えている。`false` だと次の予定まで待つ（cronと同じ）
- **`RandomizedDelaySec=30`**: 予定から0〜30秒ずらす。たくさんのマシンが同じ時刻に一斉にDBを叩くのを避ける。cronでは自分で書く

cronは「時刻に起動する」だけ、systemdは起動したプロセスの結果まで管理する。書く量は増える（2ファイル、`daemon-reload`・`enable --now`）が、cronで書いた後に気づいた落とし穴を、書く段階で考えさせられる。

## ステップ4: コンテナで定期実行

### A. ホストのcronから `docker compose run --rm`

```
* * * * * cd <リポジトリ>/day006 && /usr/local/bin/docker compose run --rm --no-deps api cleanup >> host-cron.log 2>&1
```

- `docker` をフルパスにしないと `command not found`（macOSのcronのPATHは `/usr/bin:/bin`）
- 1回0.26〜0.45秒。アプリの処理（5ms）以外はコンテナを作って消す時間
- **`docker compose logs` に何も残らない**（`--rm` でコンテナごと消える）。残るのはリダイレクトしたファイルだけ
- Docker Desktopを止めると起動すらできない。起動し直しても、`restart:` のないday6のコンテナは止まったままで、バッチは失敗し続けた

### B1. BusyBoxのcrond（[compose.cleanup.yaml](../day006/compose.cleanup.yaml) の `--profile cron`）

apiのイメージ（scratch）にはシェルもcronもないので、Alpine（BusyBoxのcrond入り）に同じバイナリを入れた。

- **環境変数も出力も、そのまま届いた**（`docker compose logs` に出る）。「コンテナでcronを使うと環境変数が渡らない・ログが出ない」は、Debian/Ubuntuのcronを入れた場合の話だった
- crond自身のログは syslog に行くので消えていた。`-d 8` で標準エラーに出す
- 失敗はログにしか出ない（コンテナは `Up` のまま、終了コードはどこにも残らない）
- **PID 1のcrondは SIGTERM で止まらない**: `docker compose stop` に10秒（day4と同じ）。`init: true` で0.18秒
- **前の回が動いていたら、その回を飛ばす**（`process already running`）。systemdは終わった直後に実行したので、ここが違う

### B2. シェルのループ（`--profile loop`）

`while true; do api cleanup; sleep 60; done`。終わってから60秒待つので**重ならない**が、起動した時刻が起点で、処理時間の分ずつ後ろにずれ、決まった時刻には揃わない。

- `profiles` で、指定した方だけを起動する（両方起動すると削除を取り合う）
- `--profile cron --profile loop down` は、サービスを指定しないと web・api・db まで消す。バッチだけなら `rm -sf cleanup-cron cleanup-loop`

## ステップ5: クラウドの定期実行

どれも作って確かめた後に消した。DBはクラウドごとに作り、接続文字列はシークレット（Secret Manager / Secrets Manager）から環境変数で渡した。アプリのコードは変えていない。

### Actionsの `schedule`: 11時間で2回しか動かなかった

5分ごと（約130回の予定）のワークフロー（[day11-schedule.yml](../.github/workflows/day11-schedule.yml)）が、マージから約11時間で2回（最初はマージの約5時間47分後）しか動かなかった。GitHubのドキュメントにも、負荷が高いと遅れたり実行されなかったりするとある。**時刻に意味がある処理や、毎回確実に走ってほしい処理には使えない**。

### GCP: Cloud Scheduler + Cloud Run Jobs + Cloud SQL

```
Cloud Scheduler（毎分、UTC）
  └─ Cloud Run Jobs の API を呼ぶ（専用のサービスアカウント。このジョブの起動だけ）
       └─ 実行ごとにコンテナを1つ起動（専用のサービスアカウント。Cloud SQLへの接続とシークレット1つだけ）
            └─ Cloud SQLへは、組み込みの接続（/cloudsql/<インスタンス> のUnixソケット）。VPCの設定は要らない
```

### AWS: EventBridge Scheduler + ECS Fargate + RDS

```
EventBridge Scheduler（毎分、UTC）
  └─ ECS の RunTask（このタスク定義の RunTask と PassRole だけのロール）
       └─ Fargateのタスク（arm64、パブリックIPあり）
            └─ RDSへは普通のTCP（sslmode=require）。タスクのセキュリティグループからの5432番だけ許可
```

設定のJSONは [aws/](aws/) にプレースホルダーで置き、[aws/render.sh](aws/render.sh) で置き換えて使った。

| 観点 | Cloud Scheduler + Cloud Run Jobs | EventBridge Scheduler + ECS |
|---|---|---|
| 起動の時刻 | 毎分 `:01〜:02` 秒 | 毎分 `:16〜:17` 秒 |
| 予定からアプリが動くまで | 10〜20秒 | 30〜40秒（止まるまでにもさらに約25秒） |
| ログ | Cloud Logging はJSONを解釈するが、**重要度が空欄**（`severity` を見るので、`level` は使われない） | CloudWatch Logs は文字列のまま |
| 失敗の記録 | 実行ごとに ✔ / X | 終了コードだけ（`stopCode` は成功と同じ `EssentialContainerExited`） |
| **スケジューラーは失敗に気づくか** | **気づかない**（失敗中も成功のまま。起動のAPIを呼べたかしか知らない） | **気づかない** |
| アプリが失敗した時のやり直し | `--max-retries`（待ち時間を延ばさず、すぐやり直す） | なし（スケジュールの `RetryPolicy` は RunTask の呼び出しの失敗だけ） |
| 前の回が動いている時（テーブルを150秒ロック） | **重ねて起動した** | **重ねて起動した** |
| 止めていた間の分 | 取り戻さない | 取り戻さない |
| DBに届かない時 | インスタンスが止まっていると、すぐ失敗 | 通信が黙って捨てられるので、5秒待って失敗 |

- Cloud Scheduler は、作った直後の最初の回を起動しなかった。Cloud SQL を起動し直すと、使えるまで約10分かかった
- 毎分起動すると、アプリの処理（数十ms）より、コンテナの用意（10〜40秒）の方がずっと長い。間隔の短い処理には向かない
- **後片付けには順番がある**: RDSが消えるまでセキュリティグループは消せない。IAMロールはポリシーを外してから。Secrets Manager は既定で7〜30日残る（`--force-delete-without-recovery`）。GCPは、サービスアカウントを消す前にプロジェクトのIAMの紐付けを外さないと `deleted:serviceAccount:...` が残る

## ステップ6: バッチの設計

### 6-1. 多重起動の防止（advisory lock）

Cloud Run Jobs と ECS は毎回別のマシンで動くので、`flock`（同じマシンのファイルのロック）では防げない。全員が共有しているDBに「実行中」の札を置く、PostgreSQLのadvisory lockを [cleanup.go](../day006/api/cleanup.go) に入れた。

```go
locked, unlock, err := tryAdvisoryLock(ctx, pool, cleanupLockKey)  // SELECT pg_try_advisory_lock($1)
if !locked {
    slog.Info("cleanup: 前の回が実行中のため、今回は何もしません", "skipped", true, ...)
    return 0
}
defer unlock()
```

- **待たない版**（`pg_try_advisory_lock`）にした。消し残しは次の回が消すので「その回は飛ばす」でよい
- **札は接続に結び付く**ので、`pool.Acquire` で1本借りたまま、札を返すまで手放さない。プロセスが落ちて接続が切れると、PostgreSQLが自動で返す
- 飛ばした時は終了コード0で、ログに `"skipped": true`（`deleted:0` と区別する）

テーブルをロックして `DELETE` を待たせ、2つ同時に実行すると、変更前は2つ目も60秒待って失敗（約54秒重なった）、変更後は**2つ目が5ミリ秒で `skipped`** になった。advisory lock は2つ目以降を止めるだけで、1つ目が遅い原因は解決しない。1台のマシンなら `flock -n` で、アプリを変えずに防げる。

### 6-2. 大量削除（区切って消す）

1文の `DELETE` は1つのトランザクションなので、時間の上限を超えると、それまでに消した分も全部巻き戻る。次の回も同じだけかかってまた巻き戻り、いつまでも減らない。件数で区切って、区切りごとに確定する形にした（`CLEANUP_BATCH_SIZE`、既定1000。`CLEANUP_TIMEOUT`、既定1分）。

```sql
-- DELETE には LIMIT が書けないので、消す行のidを副問い合わせで選ぶ
DELETE FROM links WHERE id IN (SELECT id FROM links WHERE expires_at <= now() LIMIT $1)
```

期限切れを100万件入れて、時間の上限を縮めて試した。

| 設定 | 結果 |
|---|---|
| 区切らない・上限2秒 | 433msで100万件消えた |
| 区切らない・上限200ms | 時間切れで `deleted:0`。**1件も減らない** |
| 10000件ずつ・上限200ms | 時間切れでも10万件前後が消えて残り、次の実行が続きから消した |
| 1000件ずつ・上限1分 | 全部消えた。1件あたりの時間は1文の約4倍 |

区切ると、時間切れでも前に進む。代わりに、往復と探し直しの分だけ全体は遅くなる。区切りの大きさは「上限の中に収まる」と「往復の回数」の釣り合いで決める。

### 6-3. タイムゾーン（夏時間の切り替わり）

切り替わりの日を待つ代わりに、`systemd-analyze calendar --base-time` で次の実行の時刻を計算させた（Dockerのubuntuには tzdata がないので足した）。

| ニューヨーク時間で書いた予定 | 切り替わりの日 |
|---|---|
| 秋（11/01、1:00〜1:59が2回ある）の「毎日1:30」 | 1回目の1:30だけ実行。前の回から24時間、次は25時間 |
| 春（3/14、2:00〜2:59がない）の「毎日2:30」 | **その日は実行しない** |

- **systemdは、2回ある時刻は1回目だけ、ない時刻はその日を飛ばす**。「毎日1回」のつもりが、春の切り替わりの日だけ0回になる。ほかの実装（ない時刻を直後にずらすものもある）では確かめていない
- UTCで書けば、間隔は常に24時間（現地時間でずれるだけ）

### 6-4. 冪等性とリトライ（整理）

- **処理が冪等でも、記録や集計は冪等とは限らない**（ステップ2の件数のずれ）。冪等でない処理を足すなら、重ならないようにするか、上書きの形（日付ごとの行を上書き）にする
- **`api cleanup` はアプリの中でやり直さず、次の定期実行に任せる**: 削除が冪等で、重ならず（6-1）、途中まで確定する（6-2）ので、次の回がそのままやり直しになる。DBが止まっている時にやり直しを重ねると、負荷を増やすだけ（Cloud Run Jobsで見たとおり）
- 失敗は、やり直しで隠さず検知する（→ ステップ7）。次まで待てない処理なら、スケジューラー側で回数を絞り、待ち時間を延ばしてやり直す

## ステップ7: 失敗の検知

day10のLGTMに `api cleanup` の結果を送り、2つのアラートを作った（[alerting.yaml](../day006/otel/grafana/alerting.yaml) の `day11-cleanup`）。

**短命なプロセスのメトリクスはゲージにする**: `api cleanup` は数十msで終わるので、回数のカウンターを送っても毎回「1」になり、`rate`・`increase` で数えられない。最後の値を上書きするゲージを記録し、終わる前に送り切る。

| メトリクス | 成功 | 失敗 | 飛ばした |
|---|---|---|---|
| `cleanup_last_success_seconds`（最後に成功した時刻） | 今 | 記録しない | 記録しない |
| `cleanup_result`（1: 成功 / 0: 失敗） | 1 | 0 | 記録しない |
| `cleanup_deleted` | 件数 | それまでに確定した件数 | 記録しない |

| アラート | 式 | 鳴る条件 | データなし |
|---|---|---|---|
| 最後の実行が失敗 | `min(cleanup_result{service_name="cleanup"})` | 1未満が1分 | OK |
| 3分以上成功していない（デッドマンスイッチ） | `time() - max(cleanup_last_success_seconds{...})` | 180秒を超えた | **Alerting** |

```bash
cd day006
export CLEANUP_OTLP_ENDPOINT=http://collector:4318
docker compose -f compose.yaml -f compose.otel.yaml -f compose.cleanup.yaml --profile cron up -d --build
```

- **DBを止めた**: 1分で「最後の実行が失敗」、最後の成功から3分で「3分以上成功していない」が鳴った。デッドマンスイッチは、止めた時刻ではなく**最後に成功した時刻**から数える
- **バッチのコンテナを止めた（走らなかった）**: 最後の結果は「成功」のままで新しい値が来なくなるだけなので、**「最後の実行が失敗」は鳴らない**。デッドマンスイッチだけが鳴った。5分たつとPrometheusが値そのものを「もうない」とみなし、データなしになったが、`noDataState: Alerting` にしたので鳴り続けた（day10と同じ「データなしはOK」だったら、ここで鳴り止んで誰も気づかない）
- 飛ばした時は `last_success` を更新しないので、前の回が固まって飛ばされ続けても、デッドマンスイッチで気づける
- `grafana/otel-lgtm` はデータを保存しないので、作り直した直後は最初の成功が届くまでデッドマンスイッチが鳴る

## まとめ

| | cron（Ubuntu） | systemdタイマー | BusyBoxのcrond | シェルのループ | Cloud Run Jobs | ECS |
|---|---|---|---|---|---|---|
| 環境変数 | `~/.bashrc` は読まれない | `EnvironmentFile=` | そのまま渡る | そのまま渡る | Secret Manager | Secrets Manager |
| 出力 | メール（なければ捨てる） | journald | `docker logs` | `docker logs` | Cloud Logging | CloudWatch Logs |
| 失敗の記録 | **残らない** | 終了コード・`systemctl --failed` | ログだけ | ログだけ | 実行ごとに ✔ / X | 終了コードだけ |
| 前の回が動いている時 | （試していない） | 終わった直後に次 | 飛ばす | 重ならない | **重ねる** | **重ねる** |
| 止めていた間の分 | 消える | `Persistent=true` で1回 | （試していない） | 取り戻さない | 取り戻さない | 取り戻さない |
| アプリの失敗のやり直し | なし | `Restart=`（試していない） | なし | なし | `--max-retries` | なし |

同じ「毎分 `api cleanup`」でも、失敗の残り方・重なった時・止めていた間の扱いが、仕組みごとにばらばらだった。そこで、どこに載せても安全なように、バッチの側を次のようにした: 期限切れの判定はAPIで行う、0件でもログを出し失敗は終了コードで返す、時間の上限、advisory lock で重ならない、区切って確定する、アプリの中ではやり直さない、結果をゲージで送り「失敗」と「成功が途絶えた」を見張る。

- **定期実行の仕組みは「起動する」までしか責任を持たない**: cronは「走らせた」ことしか記録せず、Cloud Scheduler も EventBridge Scheduler も、バッチが失敗し続けていても成功を返した。成否はバッチ自身が残し、それを見張る。一番気づきにくいのは「走らなかった」で、これは記録が「来ない」ことを見張るしかない（デッドマンスイッチ）
- **出力を捨てると、失敗も捨てる**。ログの重要度も、送り先の決まり（journaldは `PRIORITY`、Cloud Loggingは `severity`）に合わせないと付かない
- **よく言われる落とし穴も、実装によっては起きない**: 「cronは `/usr/local/bin` を見つけない」はUbuntuでは起きず、「コンテナでcronを使うと環境変数が渡らない」はBusyBoxのcrondでは起きなかった。使う実装で確かめる

1日分としては多すぎ、4日に分けた。ステップ5からは、私（Claude）が先に実験して結果を渡すのをやめ、「先に手順を渡し、1つずつ一緒に実行する」形に変えた。

## 後片付け（2026-10-11）

クラウドのリソースはステップ5の最後に全部消した。Actionsの `day11-schedule` は無効にした（ファイルは記録として残す）。手元のday006のコンテナは止めた（データは残る）。イメージ `day11-linux`・`day6-cleanup-cron`・`day6-cleanup-loop` は残している。
