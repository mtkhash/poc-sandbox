# day11: cron / バッチ処理（day6の期限切れリンクを定期削除する）

day6のURL短縮サービスに有効期限を追加し、**期限切れのリンクを消すバッチ**を題材に、定期実行の仕組みとバッチならではの設計を押さえる。Linuxの `cron` → systemdタイマー → コンテナ → マネージドな定期実行の順に、同じバッチを載せ替えて比べる。day9の「出力を捨てると失敗も捨てる」がcronで一番起きやすいので、失敗や「そもそも走らなかった」ことに気づける形にするところまでやる。

## ステータス

完了（2026-10-04〜2026-10-11）

## 前提: DBを常に立ち上げておかなくてよい

定期実行を本当に数日間動かすには、DBもスケジューラーも止まらない場所（クラウド）が必要になる。ただし学習が目的なら、**時間を縮めて観察する**だけで十分なので、手元のPCで進める。

- **時間を縮める**: 実行間隔は1分ごと（cronなら `* * * * *`、systemdタイマーなら `OnCalendar=minutely`）にする。有効期限は「作成から数十秒〜数分後」にしたテストデータで作る。day6を30分〜1時間ほど起動しておけば、消えていく様子・ログ・多重起動・失敗まで一通り観察できる
- **止まっている間のことは、止めて確かめる**: PCやDBが止まっている間の実行分がどうなるかは、止めておくことで逆に確かめられる（day11で確かめたいことそのもの）
  - cronは、止まっていた間の実行分がそのまま消える
  - systemdタイマーは、`Persistent=true` なら起動時に1回だけ実行する
  - DBが落ちているときにバッチが走ると、失敗する
- **クラウドの定期実行は「1回動かして消す」程度にする**（ステップ5）。本当に常に動かしたくなったら、次のどちらかにする
  - **無料で済ませる**: DBをNeonやSupabaseの無料枠のPostgreSQLにし、スケジューラーはGitHub Actionsの `schedule` か、Cloud Scheduler + Cloud Run Jobsを使う（どちらも無料枠に収まる）。Actionsの `schedule` は実行が遅れたり間引かれたりし、60日間動きのないリポジトリでは止まる
  - **day5の構成に寄せる**: Cloud SQLかRDSを使う。一番小さい構成でも月に数百〜千数百円かかり、止め忘れると課金が続くので、学習用にはあまり向かない

## 進め方（案）

1. **題材の準備（day6）**: `links` に `expires_at`（NULLなら無期限）を追加し、期限切れのコードは `404`（または `410 Gone`）を返すようにする。期限切れの行を消すバッチ（Goの小さなコマンド、例: `api/cmd/cleanup`）を作る。`init.sql` は空のボリュームの初回起動時にしか流れないので、既存のボリュームへのスキーマ変更（マイグレーション）をどうするかもここで考える
2. **Linuxの `cron`**: day9のsystemd入りUbuntuコンテナで、`crontab -e` と `* * * * *` の書式、実行ユーザー・環境変数・`PATH` が対話シェルと違う落とし穴、出力の行き先（`MAILTO`、リダイレクトで捨てると失敗も消える）を試す
3. **systemdタイマー**: 同じバッチを `.service` + `.timer` にして、`journalctl -u` でログを見る。`Persistent=`（止まっていた間の取りこぼしを起動時に実行）、`RandomizedDelaySec=`、`systemctl list-timers` をcronと比べる
4. **コンテナで定期実行**: Composeにバッチ用のコンテナを追加する案（コンテナ内でcronやループを回す）と、ホストのcron/タイマーから `docker compose run --rm` する案を比べる。「1コンテナ1プロセス」とcronデーモンの相性、ログがstdoutに出るかも確認する
5. **マネージドな定期実行（触れる程度）**: GitHub Actionsの `schedule` トリガー（遅延・間引きがある、60日間動きのないリポジトリでは止まる）、GCP Cloud Scheduler + Cloud Run Jobs、AWS EventBridge Scheduler + ECSのスケジュールタスク。day5の構成を流用できるか見る
6. **バッチの設計**:
   - **冪等性**: 2回走っても壊れない（`DELETE ... WHERE expires_at < now()` は元から冪等だが、件数の集計などを足すと崩れる例も試す）
   - **多重起動の防止**: 前回が終わる前に次が始まるケース。`flock`、PostgreSQLのadvisory lock（`pg_try_advisory_lock`）、Cloud Run Jobs / ECSの並列数の設定を比べる
   - **大量削除**: 一度に消すとロックが長引くので、件数を区切って少しずつ消す
   - **タイムゾーン**: cron・クラウドの定期実行はUTC基準が多い。`CRON_TZ`・`TZ` の効き方、夏時間のある地域で1日に2回/0回走る問題
   - **失敗時のリトライ**: 終了コードで失敗を伝える。リトライはどの層でやるか（バッチ内 / スケジューラー）
7. **失敗の検知（day10とつなぐ）**: バッチの結果（削除件数・所要時間・成否）をログとメトリクスで出し、day10のLGTMで「失敗した」と「決まった時刻に走らなかった」（最後に成功した時刻が古い＝デッドマンスイッチ）の両方をアラートにする
8. **まとめ**: cron / systemdタイマー / Compose / クラウドの比較表

## ステップ1: 題材の準備（2026-10-04）

day6に有効期限と、期限切れの行を消すバッチを足した。着手時に決めたこと:

| 項目 | 決めたこと | 理由 |
|---|---|---|
| 期限切れの応答 | **404**（410にしない） | 410を返せるのは「期限切れ〜バッチが消すまで」の間だけで、消えた後は404になる。バッチが走ったかどうかで応答が変わらないよう404にそろえた |
| 期限切れの判定 | **API（`Resolve`）が `expires_at > now()` で判定する**。バッチは掃除だけ | バッチが止まっても動作は正しいまま（行が溜まるだけ）。「バッチが走らなかった」をステップ7で観察する時、影響がDBの容量だけに限られる |
| 期限の指定 | `POST /api/links` の `expiresInSeconds`（1秒〜365日、省略で無期限）。画面は変えない | 数十秒で切れるテストデータをcurlで作れればよい。画面を変えるとday8のE2Eテストにも波及する |
| スキーマの変更 | `db/init.sql` → `db/migrations/001_init.sql`・`002_expires_at.sql`。ディレクトリごと `initdb.d` にマウントし、既存のボリュームには手で流す | ツール（goose・golang-migrate）は入れず、何度流しても壊れない書き方（`IF NOT EXISTS`）で代わりにする |
| バッチの置き場所 | 同じバイナリのサブコマンド `api cleanup`（[cleanup.go](../day006/api/cleanup.go)） | apiは全部 `package main` なので、`cmd/cleanup` に分けるとStoreを別パッケージに切り出す必要がある。同じイメージならステップ4で `docker compose run --rm api cleanup` するだけで済む |

バッチの中身（今は1文だけ。件数を区切る・ロックはステップ6で足す）:

```sql
DELETE FROM links WHERE expires_at <= now()
```

- 期限切れでまだ消えていない行も一覧（`GET /api/links`）には出す。バッチで消えていく様子を一覧で見られるように
- 結果は0件でも1行ログに出す（`"deleted":0`）。「走ったが消すものがなかった」と「走らなかった」をログで区別するため
- 失敗は終了コードで返す（DBにつながらない・削除に失敗 → 1、不明なサブコマンド → 2）。cronやタイマーに失敗を伝える手段はこれだけ
- 接続を含めて1分の上限を付けた。DBが固まっても、次の実行まで居座らないように

### 動作確認

**マイグレーションを流す前に新しいapiを入れると**、起動もヘルスチェックも通るのに、一覧・作成がすべて500になった:

```
"msg":"一覧の取得に失敗しました","err":"ERROR: column \"expires_at\" does not exist (SQLSTATE 42703)"
```

`002_expires_at.sql` を手で流すと直った。2回流しても `NOTICE: ... already exists, skipping` になるだけで壊れない。

期限5秒のリンクで流れを確認:

| 操作 | 結果 |
|---|---|
| 作成直後に `GET /{code}` | 302 |
| 6秒後に `GET /{code}` | **404**（行は一覧に残っている） |
| `docker compose run --rm --no-deps api cleanup` | `"deleted":1`、終了コード0 |
| もう一度 cleanup | `"deleted":0`、終了コード0（冪等） |
| DBを止めて cleanup | `"cleanup: DBに接続できません" ... no such host`、終了コード1 |
| `api foo` | 終了コード2 |

空のボリュームで `postgres:18-alpine` を起動すると、`001_init.sql` → `002_expires_at.sql` の順に流れることも確認した。

### 気づいたこと

- **ヘルスチェックはスキーマのずれに気づかない**: `/healthz` はDBに問い合わせないので、列がなくても200のまま。Composeもapiを「起動済み」として扱う。コードとスキーマのどちらを先に出すかの順番（先にマイグレーション、後からコード）は、デプロイの手順で守るしかない。列を足すだけなら、先に流しても古いapiは困らない（知らない列を無視する）
- **期限の時刻はAPIの時計、判定はDBの時計**: `expiresInSeconds` からの計算はAPI（`time.Now()`）で、`Resolve` とバッチは `now()`（DB）で判定する。同じホストなら同じ時計だが、別のマシンに分かれると時計のずれの分だけ前後する。判定とバッチは同じ時計（DB）にそろえたので、「リダイレクトされないのに消えない」ずれは起きない
- **手元で通ったテストがCIでだけ落ちた**: 期限切れの行の `expiresAt` を比べるテストで、期待値をPostgreSQLの精度（マイクロ秒）に切り詰めていた。メモリ版はナノ秒のまま持つので本来は一致しないが、macOSは `time.Now()` がマイクロ秒単位なので手元では一致し、Linux（CI、ナノ秒単位）でだけ落ちた。両方を切り詰めて比べるよう直した
- **テストで手元のデータを消さない**: `TestPostgresStore` はテーブルを `TRUNCATE` する。動いているdbコンテナに `shortener_test` を別に作り、マイグレーションを流してからそこに向けて実行した

## ステップ2: Linuxの `cron`（2026-10-04）

day9のsystemd入りUbuntu 26.04に、`cron` と day6 の `api` バイナリを入れたイメージ（[linux/Dockerfile](linux/Dockerfile)）を作り、day6のComposeのネットワークにつないだ（コンテナから `db` の名前でDBに届く）。

```bash
cd day011/linux
# day006/api は名前付きのビルドコンテキストで渡す（Dockerfileの COPY --from=api）
docker build -t day11-linux --build-context api=../../day006/api .
docker run -d --name day11-linux --privileged --cgroupns=host \
  -v /sys/fs/cgroup:/sys/fs/cgroup:rw --network day6_default day11-linux
```

一般ユーザー `app` のcrontabで、毎分 `api cleanup` を回した。

### 手で動くのに、cronだと動かない

`~/.bashrc` に `export DATABASE_URL=...` を書き、手で `api cleanup` を実行すると動く。同じコマンドを `* * * * * api cleanup` と書くと:

```
CRON[186]: (app) CMD (api cleanup)
CRON[184]: (CRON) info (No MTA installed, discarding output)
```

syslogには「実行した」「出力は捨てた」しか残らない。**終了コードも原因も記録されない**。cronはジョブの出力をメールで送ろうとするが、メールの送信プログラム（MTA）が入っていないので捨てている。出力を `>> cleanup.log 2>&1` でファイルに向けて、初めて原因が見えた:

```
{"level":"ERROR","msg":"cleanup: DATABASE_URL が未設定です"}
```

cronのジョブは対話シェルではないので、`~/.bashrc`（も `~/.profile` も）読まれない。ジョブに渡っていた環境変数を `env` で出すとこれだけだった:

```
HOME=/home/app
LOGNAME=app
PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/usr/games:/usr/local/games:/snap/bin
SHELL=/bin/sh
PWD=/home/app
```

3つの書き方を並べて1分待った結果:

| crontabの行 | 結果 |
|---|---|
| A: 先頭に `DATABASE_URL=...` の行を置き、`api cleanup >> a.log 2>&1` | 動いた |
| B: `cleanup.sh >> b.log 2>&1`（`~/bin` に置いたスクリプト。ログインシェルなら `which` で見つかる） | `/bin/sh: 1: cleanup.sh: not found` |
| C: `api cleanup >> c-$(date +%F).log 2>&1` | **ファイルができない**。syslogのコマンドが `CMD (api cleanup >> c-$(date +)` で切れている。エラーは「No MTA ... discarding output」の1行だけ |

- **PATHは予想と違った**: cronの既定のPATHは `/usr/bin:/bin` で、`/usr/local/bin` の `api` は見つからないと予想していた。しかしUbuntuの `/etc/pam.d/cron` は `pam_env` で `/etc/environment` を読むので、そこに書かれたPATH（`/usr/local/bin` を含む）が渡っていた。見つからなかったのは、ログインシェルの `~/.profile` でだけPATHに足される `~/bin` の方だった。ディストリビューションによって違うので、crontabにはフルパスで書くか、先頭で `PATH=` を設定する
- **`%` はcrontabでは改行**: `%` より後はコマンドの標準入力として渡される。`date +%F` を使うなら `\%` と書く。失敗しても出力は捨てられるので、「ファイルができない」以外に何も分からない
- **カレントディレクトリはホーム**: `>> cleanup.log` は `/home/app/cleanup.log` にできた
- **シェルは `/bin/sh`（dash）**: bashの書き方（`[[ ]]`・`source` など）を直接書くと動かない

### 失敗が見えるか: ファイルに残す vs `>/dev/null 2>&1`

2つのジョブを同じ毎分で並べ、途中でDBを止めた（`docker compose stop db`）:

```
* * * * * api cleanup >> cleanup.log 2>&1
* * * * * api cleanup > /dev/null 2>&1
```

| 時刻 | `cleanup.log` | `/dev/null` の方 |
|---|---|---|
| 13:38 | `deleted:3` | （分からない） |
| 13:39 | `deleted:0` | （分からない） |
| 13:40 | `deleted:0` | （分からない） |
| 13:41（DB停止中） | `ERROR ... hostname resolving error` | syslogに `CMD (...)` の1行。**成功した時と同じ** |
| 13:42（DB停止中） | `ERROR` | 同上 |

- `>/dev/null 2>&1` の方は、成功も失敗もsyslogの見た目が全く同じだった。day9のlogrotateの `postrotate` と同じで、**出力を捨てると失敗も捨てる**
- **件数の記録が合わなかった**: テストデータ7件（期限20秒×3、70秒×2、130秒×2）はすべて消えたのに、`cleanup.log` で数えたのは3件だけ。同じ時刻に走った `/dev/null` 側が残りの4件を先に消していた。`DELETE` 自体は何度走っても壊れない（冪等）が、「何件消したか」の記録は、同じ仕事を2つが取り合うとずれる（ステップ6の多重起動・冪等性につながる）

### 止まっていた間の実行分は消える

13:42:15にcronを止め（`systemctl stop cron`）、期限5秒のリンクを3件作り、13:44:45に起動した:

```
13:42:01 CRON: (app) CMD (api cleanup >> cleanup.log 2>&1)
13:44:45 cron: (CRON) INFO (Skipping @reboot jobs -- not system startup)
13:45:01 CRON: (app) CMD (api cleanup >> cleanup.log 2>&1)     ← deleted:3
```

13:43・13:44の分は、起動した時にも後からも実行されなかった。**取りこぼしたという記録もどこにも残らない**。`cleanup.log` を見ると、時刻が飛んでいるだけ。削除のように「次の回でまとめて片付く」処理なら困らないが、「毎日0時の集計」のような処理だと、その日の分が丸ごと抜ける。

### 気づいたこと

- **cronは「走らせた」ことしか記録しない**: 成否・終了コード・所要時間は、ジョブの側で残すしかない。`api cleanup` が0件でも1行出すようにしておいたので、「走った」と「走らなかった」を見分けられた（ステップ1で決めたこと）
- **出力の既定の行き先はメール**: MTAがあれば `/var/mail/app` に届く（`MAILTO=` で宛先を変えられる）。ただし誰も読まないローカルのメールボックスに溜まるだけのことが多い。ここではMTAを入れていないので試していない
- **`>> cleanup.log` はローテーションされない**: 毎分1行ずつ増え続ける。day9のlogrotateの対象に入れるか、journaldに任せる（ステップ3のsystemdタイマー）必要がある

## ステップ3: systemdタイマー（2026-10-09）

ステップ2と同じコンテナ（cronは `systemctl stop cron` で止めた）で、同じ `api cleanup` を `.service` + `.timer` にした（[linux/systemd/](linux/systemd/)）。

```bash
# 接続文字列は root だけが読めるファイルに置く（ユニットの EnvironmentFile= で読む）
docker exec day11-linux bash -c 'mkdir -p /etc/day11 && echo "DATABASE_URL=postgres://app:app@db:5432/shortener" > /etc/day11/cleanup.env && chmod 600 /etc/day11/cleanup.env'
docker cp systemd/cleanup.service day11-linux:/etc/systemd/system/
docker cp systemd/cleanup.timer day11-linux:/etc/systemd/system/
docker exec day11-linux systemctl daemon-reload
docker exec day11-linux systemctl enable --now cleanup.timer
docker exec day11-linux journalctl -u cleanup.service        # 結果
docker exec day11-linux systemctl list-timers cleanup.timer  # 前回・次回の時刻
```

cronでつまずいた所は、書く段階で解消される:

| cronでの問題（ステップ2） | systemdタイマー |
|---|---|
| `~/.bashrc` の環境変数が読まれない | 最初から読まれない前提で、`EnvironmentFile=`（または `Environment=`）に書く。rootだけが読めるファイルに分けられる |
| PATHがディストリビューションによって違う | `ExecStart=` はシェルを通さず、フルパスで書く |
| `%` が改行になる | `%` は指定子（`%h` = ホームなど）で、`%%` と書く。ただしシェルを通さないので `$(date ...)` もそもそも使えない |
| 出力はメール（MTAがなければ捨てる） | stdout・stderrはjournaldに入る |

### 毎分の予定なのに、0秒に走らない

最初は `OnCalendar=minutely` だけで動かした。`list-timers` の次回（NEXT）は `10:25:00` と出るのに、実際の起動は `10:22:48`・`10:23:38`・`10:24:48` だった。

`AccuracySec=`（既定は1分）の範囲で、systemdが起動の時刻をずらしている。他のタイマーとまとめて起こすことで、CPUを眠らせておける時間を延ばすため。`AccuracySec=1s` にすると、`10:26:00.95`・`10:27:00.95` と毎分ちょうどに走るようになった。日次のバッチなら1分のずれは気にならないが、「毎時0分に集計」のように時刻に意味があるなら指定する。

### 失敗は3か所に残る

DBを止めて（`docker compose stop db`）2回分待った:

```
10:28:01 api[576]: {"level":"ERROR","msg":"cleanup: DBに接続できません","err":"... no such host ..."}
10:28:01 systemd[1]: cleanup.service: Main process exited, code=exited, status=1/FAILURE
10:28:01 systemd[1]: cleanup.service: Failed with result 'exit-code'.
10:28:01 systemd[1]: Failed to start cleanup.service - day006: 期限切れのリンクを消す（api cleanup）.
```

- **アプリのログ**: stdoutのJSONがそのままjournaldに入る。何もしなくても `journalctl -u cleanup.service` に出る
- **終了コード**: `status=1/FAILURE`。cronは終了コードをどこにも残さなかった
- **ユニットの状態**: `systemctl --failed` に `cleanup.service  failed` と出る。次に成功すると戻る

ただし、アプリのERRORの行は、journaldでは優先度info扱いのまま（day009の「stderrに書いても `PRIORITY=6`」と同じ）。`journalctl -u cleanup.service -p err` で出るのはsystemdの `Failed to start ...` の方だけ。失敗を拾うなら、アプリのログの `level` ではなく、systemdの側（ユニットの状態・`Failed to start`）を見るのが確実。`OnFailure=` に別のユニットを書けば、失敗した時に通知を送る処理も起動できる（今回は試していない）。

### 処理が間隔より長いと、終わった直後に次が走る

実験の間だけ、ドロップイン（`cleanup.service.d/slow.conf`）で `ExecStartPre=/bin/sleep 90` を足し、1回に90秒かかるようにした:

```
10:30:00.948 Starting cleanup.service
10:31:31.061 Finished cleanup.service
10:31:31.064 Starting cleanup.service    ← 10:31:00の予定。前の回が終わるのを待って、すぐ始まった
10:33:01.176 Finished cleanup.service
10:33:01.179 Starting cleanup.service
```

- **2つ同時には動かない**: `Type=oneshot` は、終わるまでユニットが「起動中（activating）」のまま。その間に来た予定で、もう1つ起動されることはない。cronはこういう時、構わず2つ目を起動する（ステップ6で確かめる）
- **ただし、予定は捨てられない**: 実行中に来た予定は、前の回が終わった直後に実行された。結果として、休みなく90秒ごとに走り続けた。「重ならない」と「間隔が空く」は別で、DBが遅い時などに、少しも休まずに負荷をかけ続けることになる
- 実行中は `list-timers` の次回（NEXT）が `-` になる

### 止まっていた間の実行分（`Persistent=`）

コンテナごと3分止めて（マシンが落ちていた代わり）、その間に期限5秒のリンクを1件作り、起動した:

| | 停止 → 起動 | 起動した後の最初の実行 |
|---|---|---|
| `Persistent=true` | 10:35:08 → 10:38:08 | **10:38:09**（起動の1秒後。`deleted:1`）。逃した3回分のうち1回だけ |
| `Persistent=false` | 10:38:29 → 10:41:30 | 10:42:00（次の予定まで待つ。cronと同じ） |

`Persistent=true` は、`/var/lib/systemd/timers/stamp-cleanup.timer`（中身が空のファイル）の更新時刻で、最後に実行した時刻を覚えている。起動した時に「その後に予定の時刻を過ぎていたか」を見て、過ぎていれば1回だけ実行する。`false` にすると、起動した後の `list-timers` の前回（LAST）も `-` になった。

コンテナを再起動しても、コンテナの中の `journalctl -b`（今回の起動の分だけ）では前回の起動の分と区別できなかった。起動の区切り（boot ID）はホストのカーネルのものなので、コンテナの再起動では変わらない。

### `RandomizedDelaySec=`

`RandomizedDelaySec=30` を足すと、予定の時刻から0〜30秒の範囲でずらして起動する（3回で11.9秒・9.9秒・11.9秒）。たくさんのマシンが同じ時刻に一斉にDBやAPIを叩くのを避けるためのもの。cronには同じ機能がなく、`sleep $((RANDOM % 30))` のように自分で書く（`/bin/sh` では `$RANDOM` が使えない点も含め、ステップ2の落とし穴がそのまま乗る）。

設定を足して `restart` した時（10:42:19）に1回すぐ走ったが、その分の予定（10:42:00）は実行済みだった。ずらした時刻（10:42:00 + 遅延）がまだ来ていないので、取りこぼしたと判定されたのかもしれない（確かめていない）。

### 気づいたこと

- **cronは「時刻に起動する」だけ、systemdは「ユニットを管理する」**: 起動したプロセスの結果（終了コード・ログ・状態）までsystemdが持っているので、「失敗したか」「いつ最後に走ったか」が `systemctl` だけで分かった。cronはジョブの側で全部残す必要があった
- **書く量は増える**: crontabは1行、systemdは2ファイルで、`daemon-reload` と `enable --now` も要る。その代わり、cronで書いてから気づいた落とし穴（環境変数・PATH・出力）は、書く段階で考えさせられる
- **既定値に、知らないとハマるものがある**: `AccuracySec=` の既定が1分なのは、「毎分」の予定だとずれが目立つ。`Persistent=` の既定は `false` で、cronと同じく止まっていた間の分は消える

## ステップ4: コンテナで定期実行（2026-10-10）

2つの方式を比べた。

- **A. ホストのcronから `docker compose run --rm` する**: Macのcrontabに1行登録した（実験後に `crontab -r` で元の空の状態に戻した）
- **B. Composeにバッチ用のコンテナを足す**: [day006/compose.cleanup.yaml](../day006/compose.cleanup.yaml) と [day006/cleanup/](../day006/cleanup/)。apiのイメージは `scratch` でシェルもcronもないので、Alpine 3.24（BusyBoxのcrond・sh・sleepが入っている）に同じバイナリを入れた。中で回す方法として、B1: BusyBoxのcrond と B2: シェルのループ を比べた

### A. ホストのcronから `docker compose run --rm`

```
* * * * * cd ~/Projects/101projects/day006 && /usr/local/bin/docker compose run --rm --no-deps api cleanup >> host-cron.log 2>&1
```

| 試したこと | 結果 |
|---|---|
| `docker` をフルパスにしない | `/bin/sh: docker: command not found`。macOSのcronのPATHは `/usr/bin:/bin` で、Ubuntu（ステップ2）のように `/etc/environment` も読まない。`docker` は `/usr/local/bin` にある |
| フルパスにする | 動いた。1回にかかる時間は0.26〜0.45秒で、アプリの処理（5ms）以外のほとんどはコンテナを作って消す時間 |
| `docker compose logs` を見る | **何も残っていない**。`--rm` でコンテナごとログも消える。残るのはホストのcronでリダイレクトしたファイルだけ |
| Docker Desktopを止める | `Cannot connect to the Docker daemon at unix:///.../docker.sock`。アプリのログは1行も出ない（起動すらできない） |
| Docker Desktopを起動し直す | day006のコンテナは `Exited (255)` のまま戻らなかった（`restart:` を指定していない）。バッチは `DBに接続できません` で失敗し続けた。起動し直した直後は、コンテナの起動に6〜7秒かかっていた |

ホスト側の方式は、ホストのcronの落とし穴（ステップ2）がそのまま乗った上に、「Dockerが動いているか」「Composeのサービスが起動しているか」にも左右される。

### B1. BusyBoxのcrond（`--profile cron`）

`CMD ["crond", "-f"]`、crontabは `* * * * * api cleanup` で起動した。

- **環境変数も出力も、そのまま届いた**: Composeの `environment` の `DATABASE_URL` がジョブに渡り、ジョブの出力（アプリのJSONのログ）は `docker compose logs cleanup-cron` に出た。ステップ2のDebianのcron（環境変数は消え、出力はメール → MTAがないので捨てる）とは実装が違う。「コンテナでcronを使うと環境変数が渡らない・ログが出ない」とよく言われるのは、Debian/Ubuntuのcronを入れた場合の話だった
- **crond自身のログは消えていた**: 既定の行き先はsyslogで、コンテナにはsyslogがない。`-d 8` で標準エラーに出すと、実行ごとに `crond: USER root pid 8 cmd api cleanup` が出るようになった
- **失敗はログにしか出ない**: DBを止めると、ERRORの行は `docker compose logs` に出たが、コンテナは `Up` のまま。ジョブの終了コードはどこにも残らない（systemdの `failed` にあたるものがない）
- **PID 1のcrondは止まらない**: `docker compose stop` に10.19秒かかり、終了コード137（SIGKILL）。PID 1はシグナルの既定の動作が効かず、crondはSIGTERMを処理しないので、10秒の猶予が切れるまで待たされた（day004のPID 1の問題と同じ）。`init: true`（PID 1に `docker-init` を置き、crondはその子にする）で0.18秒・終了コード143になった
- **前の回が動いていたら、次の回を飛ばす**: ジョブを「90秒待ってからcleanup」に差し替えると、`crond: user root: process already running: ...` と出てその回は実行されなかった（後からも実行されない）。systemdタイマー（ステップ3）は前の回が終わった直後に実行したので、ここが違う。ただし、crontabを書き換えて読み直した直後の1回は、前の回を見失ったらしく2つ同時に動いた（原因は確かめていない）

### B2. シェルのループ（`--profile loop`）

```yaml
command: ["sh", "-c", "while true; do api cleanup; sleep 60; done"]
```

```
02:14:07.928  ← コンテナを起動した時刻が起点
02:15:07.948
02:16:07.968
02:17:08.000  ← 1回あたり約20ms（処理時間）ずつ後ろにずれる
```

- 前の回が終わってから60秒待つので、**重なることはない**
- 決まった時刻（毎分0秒、毎日3:00など）には揃わない。コンテナを作り直すたびに起点も変わる
- 環境変数・ログはcrondと同じく、そのまま届く。`init: true` があれば止めるのも0.18秒
- 止まっていた間の分は、当然取り戻さない

### 気づいたこと

- **「コンテナでcron」の落とし穴は、どのcronを入れるかで変わる**: BusyBoxのcrondは環境変数を渡し、出力もそのままstdoutに出した。手で確かめずに「cronはコンテナと相性が悪い」と覚えていると、半分は外れていた。逆に、PID 1の問題（`init: true`）と、crond自身のログの行き先（`-d`）はcronの種類によらず残る
- **ホストから `run --rm` は手軽だが、記録が残らない**: コンテナが消えるので、`docker compose logs` で後から追えない。ホストのcronの出力の扱い（ステップ2）を自分でやる必要がある
- **コンテナの中で回すと、「失敗」がコンテナの状態に出ない**: crondもループも動き続けるので、`docker compose ps` は常に `Up`。失敗に気づくにはログを見るしかない（ステップ7で、ログとメトリクスからアラートにする）
- **profilesで同時起動を防いだ**: 両方のサービスを書いておくと、`up` で2つとも起動して削除を取り合う（ステップ2で件数が合わなかったのと同じ）。`profiles` を付けると、`--profile` で指定した方だけが起動する
- **`down` はサービスを指定しないと全部消す**: 片付けで `--profile cron --profile loop down` を実行したら、web・api・dbのコンテナまで消えた（ボリュームは残るのでデータは無事）。バッチだけ消すなら `rm -sf cleanup-cron cleanup-loop`

## ステップ5: マネージドな定期実行（2026-10-10〜11）

3つを試した。どれも作った後に消した（後片付けの手順は最後）。

- **5-1. GitHub Actionsの `schedule`**: 時刻を出すだけのワークフロー（[day11-schedule.yml](../.github/workflows/day11-schedule.yml)）を5分ごとに動かした
- **5-2. GCP**: Cloud Scheduler（毎分）→ Cloud Run Jobs（day006のapiのイメージに `cleanup` を渡す）→ Cloud SQL（PostgreSQL 18・db-f1-micro）
- **5-3. AWS**: EventBridge Scheduler（毎分）→ ECS Fargate（arm64）のタスク → RDS for PostgreSQL（18.6・db.t4g.micro）

DBはクラウドごとに作った（手元のDBにはクラウドから届かないため）。接続文字列はどちらもシークレット（Secret Manager / Secrets Manager）に置き、環境変数 `DATABASE_URL` としてバッチに渡した。アプリのコードは変えていない。

### 5-1. Actionsの `schedule`: 11時間で2回しか動かなかった

PRをマージ（2026-10-10 05:33:40 UTC）してから無効にするまでの約11時間で、動いたのは次の2回だけだった。5分ごとなら約130回動くはずだった。

```
2026-10-10T11:21:09Z  schedule   ← マージから約5時間47分後
2026-10-10T16:17:09Z  schedule
```

GitHubのドキュメントにも、`schedule` は負荷が高いと遅れたり実行されなかったりするとある。仕事で使った時も1時間近いずれがあった。privateリポジトリだからか、時間帯のせいかは、この記録からは分からない。**時刻に意味がある処理や、毎回確実に走ってほしい処理には使えない**。「たまに走ればよい」掃除や、依存関係の定期チェックくらいに向く。

### 5-2. GCP: Cloud Scheduler + Cloud Run Jobs + Cloud SQL

```
Cloud Scheduler（* * * * *、UTC）
  └─ Cloud Run JobsのAPI（jobs/day11-cleanup:run）をPOST（専用のサービスアカウント day11-scheduler）
       └─ 実行（execution）ごとにコンテナを1つ起動（専用のサービスアカウント day11-cleanup）
            └─ Cloud SQLへは、Cloud Runに組み込まれた接続（/cloudsql/<インスタンス名> のUnixソケット）
```

- 接続文字列は `postgres://app:...@/shortener?host=/cloudsql/<プロジェクト>:<リージョン>:day11-db`。ホスト名を書かず、`host=` にソケットのディレクトリを渡す。VPCの設定はいらなかった
- イメージはamd64でビルドした（Cloud RunはAMD64）。day006のDockerfileはGoのクロスコンパイルなので、Mac（arm64）でも速くビルドできた
- サービスアカウントは2つに分けた。バッチ用（Cloud SQLへの接続と、シークレット1つの読み取りだけ）と、Cloud Scheduler用（このジョブの起動だけ）

| 試したこと | 結果 |
|---|---|
| 毎分の起動 | 毎分 `:01〜:02` 秒にジョブの実行が作られた。予定の時刻は `06:53:01.4` のように少しずらされている |
| 作った直後の最初の回 | 作成（06:39:25）の35秒後の06:40の回は**起動されなかった**。最初は06:41 |
| 起動からアプリが動くまで | 8〜17秒（最初の手動の実行は約46秒） |
| アプリのログ | JSONの行はCloud Loggingが `jsonPayload` として解釈した。ただし**重要度（SEVERITY）が空欄**。Cloud Loggingが読むのは `severity` というフィールドで、アプリの `level` は使われない。ERRORのログでも空欄のまま |
| Cloud SQLを止める（`--activation-policy NEVER`） | 実行の一覧に `X`（`0 / 1`）。Cloud Runの記録には重要度が付く（`Container called exit(1).` がWARNING、実行の失敗がERROR）。Cloud Runに組み込まれた接続の仕組みのログに、`Error 409: ... invalidState`（インスタンスが使えない状態）が出た |
| Cloud Schedulerから見た状態 | 失敗中も `status: {}`（成功）のまま。**起動のAPIを呼べたかどうかしか知らない** |
| `--max-retries 2` | 1回の実行の中で、試行0・1・2と3回試した。間隔は17秒・8秒で、待ち時間をだんだん延ばす仕組みはない。DBが止まっている間、毎分3回つなぎに行くことになる |
| Cloud SQLを起動し直す（`ALWAYS`） | 使えるようになるまで約10分。gcloudは途中で待つのをやめて `failed` と表示したが、操作は続いていた |
| テーブルを150秒ロック | 07:14の回（07:14:07〜07:15:18）が終わる前に07:15の回（07:15:07〜）が始まり、**約11秒重なった**。どちらも1分の上限で失敗し、ロックが解けた後の回は約11秒待って成功した |
| 3分間一時停止（`pause` → `resume`） | 止めていた3回分は抜けた。再開後は次の毎分の時刻まで待った（**取り戻さない**） |

### 5-3. AWS: EventBridge Scheduler + ECS Fargate + RDS

```
EventBridge Scheduler（cron(* * * * ? *)、UTC、Mode=OFF）
  └─ ECSの RunTask（ロール day11-scheduler。このタスク定義の RunTask と、実行ロールを渡す PassRole だけ）
       └─ Fargateのタスク（arm64、実行ロール day11-ecs-exec）。既定のVPC、パブリックIPあり（ECRからイメージを取るため）
            └─ RDSへは普通のTCP（sslmode=require）。セキュリティグループで、タスクのセキュリティグループからの5432番だけ許可
```

設定のJSONは [aws/](aws/) に置いた。アカウントIDやARNを書かないよう、`ACCOUNT_ID` などのプレースホルダーにしてあり、[aws/render.sh](aws/render.sh) でターミナルの変数に置き換えて `/tmp/day11-aws/` に書き出してから使った。

| 試したこと | 結果 |
|---|---|
| 毎分の起動 | 毎分 `:16〜:17` 秒にタスクが作られた（`Mode=OFF` でも約16秒遅れる） |
| 作った直後の最初の回 | 作成（23:57:51）の9秒後の23:58の回も起動された（32秒後にタスクの作成） |
| 起動からアプリが動くまで | タスクの作成からコンテナの開始まで15〜25秒。予定の時刻から数えると、アプリが動くのは毎分30〜40秒ごろ。アプリが終わってからタスクが止まるまでにも約23〜27秒かかる |
| 誰が起動したか | タスクの `startedBy` が `chronos-schedule/day11-cleanup-every...`（手で起動したタスクは `None`） |
| アプリのログ | CloudWatch LogsはJSONの行を文字列のまま保存する。重要度を付ける仕組みはない。ログストリームはタスクごと（`cleanup/cleanup/<タスクID>`） |
| DBに届かなくする（セキュリティグループの許可を外す） | 通信が黙って捨てられるので、アプリは接続確認の上限（5秒）まで待ってから `context deadline exceeded` で失敗した。GCP（インスタンスが止まっていると、すぐ失敗）とは、失敗するまでの時間が違う |
| タスクの状態 | 終了コードは1だが、`stopCode` は成功した時と同じ `EssentialContainerExited`。**失敗かどうかは終了コードを見るしかない** |
| スケジューラーから見た状態 | CloudWatchのメトリクスは `InvocationAttemptCount`（起動を試みた回数）が毎分1のまま。アプリの失敗は知らない |
| アプリが失敗した時のやり直し | **設定がない**。スケジュールの `RetryPolicy` は、RunTaskのAPIの呼び出しが失敗した時のもの。やり直したければStep Functionsなどを挟む（試していない） |
| テーブルを150秒ロック | 2つのタスクが同時に `RUNNING` になった。アプリが動いていた時間で約6秒、タスクとしては約33秒重なった |
| 4分間無効化（`update-schedule --state DISABLED` → `ENABLED`） | 無効にしていた4回分は抜けた（**取り戻さない**）。`update-schedule` は設定を丸ごと置き換えるので、作った時と同じ項目を全部渡す必要があった |

### クラウドの定期実行の比較

| 観点 | Actionsの `schedule` | Cloud Scheduler + Cloud Run Jobs | EventBridge Scheduler + ECS |
|---|---|---|---|
| 時刻の正確さ | 11時間で2回。あてにならない | 毎分 `:01〜:02` 秒に起動 | 毎分 `:16〜:17` 秒に起動 |
| 予定の時刻からアプリが動くまで | （測れず） | 10〜20秒 | 30〜40秒 |
| 失敗の記録 | ワークフローの実行の成否 | 実行ごとに ✔ / X。プラットフォームの記録に重要度が付く | タスクの終了コードを見る |
| スケジューラーは失敗に気づくか | — | 気づかない | 気づかない |
| アプリが失敗した時のやり直し | （ジョブの再実行は手動） | `--max-retries` | なし |
| 重なった時 | （試していない） | 構わず起動する | 構わず起動する |
| 止めていた間の分 | （試していない） | 取り戻さない | 取り戻さない |
| 用意するもの | ワークフローのファイル1つ | サービスアカウント2つ・シークレット・Artifact Registry | セキュリティグループ2つ・IAMロール2つ・シークレット・ECR・ロググループ・クラスター・タスク定義 |

### 気づいたこと

- **スケジューラーは「起動した」ところまでしか知らない**: Cloud SchedulerもEventBridge Schedulerも、バッチが失敗し続けていても「成功」を返していた。cron（ステップ2）が「走らせた」ことしか記録しなかったのと同じ構図で、成否は実行する側（Cloud Run Jobs・ECS）か、アプリのログで見るしかない。ステップ7のアラートは、スケジューラーではなく、バッチの結果の方を見る必要がある
- **重なりも、止めていた間の分も、クラウドは何もしてくれない**: どちらのクラウドも、前の回が動いていても次を起動し、止めていた間の分は取り戻さなかった。systemdタイマー（重ならない・`Persistent=true` で取り戻す）の方が、この点は面倒を見てくれる。重なってはいけないバッチは、アプリ側でロックを取る（ステップ6）
- **ログの重要度は、送り先の決まりに合わせないと付かない**: Cloud Loggingは `severity`、journaldは `PRIORITY` を見る。アプリが `level` に書いても、どちらも重要度として扱わなかった（day009と同じ）。Cloud Runで使うなら、slogの出力の `level` を `severity` という名前でも出すと、Cloud Loggingの重要度の絞り込みやアラートが効く
- **「ずっと動かしておく」と、起動のたびの準備の時間が見えてくる**: 毎分起動すると、アプリの処理（数十ミリ秒）より、コンテナの用意（10〜40秒）の方がずっと長い。1日1回のバッチなら問題にならないが、間隔の短い処理には向かない
- **後片付けには順番がある**: RDSが消えるまでセキュリティグループは消せない。IAMロールは、付けたポリシーを外してからでないと消せない。Secrets Managerのシークレットは、既定では7〜30日間復元できる状態で残る（`--force-delete-without-recovery` ですぐ消した）。GCPは、サービスアカウントを消す前にプロジェクトのIAMの紐付けを外さないと、`deleted:serviceAccount:...` として残る

### 後片付け

作ったものはすべて消した（2026-10-11）。消し忘れがないことは、それぞれの一覧のコマンドで確認した。

- Actions: `gh workflow disable day11-schedule.yml`（ワークフローのファイルは記録として残す）
- AWS: スケジュール → スケジューラーのロール → RDS（`--skip-final-snapshot`）→ ECSのクラスター → タスク定義（登録解除 → 削除）→ ロググループ → 実行ロール → シークレット（`--force-delete-without-recovery`）→ ECR（`--force`）→ RDSの削除の完了を待つ → セキュリティグループ（DB用 → タスク用）
- GCP: Cloud Schedulerのジョブ → Cloud Run Jobs → Cloud SQL → シークレット → プロジェクトのIAMの紐付け（`roles/cloudsql.client`）→ サービスアカウント2つ → Artifact Registry。有効にしたAPIは、費用がかからないので残した

## ステップ6: バッチの設計（2026-10-11〜）

| 小ステップ | テーマ | コードの変更 |
|---|---|---|
| 6-1 | 多重起動の防止 | `cleanup.go` にadvisory lock |
| 6-2 | 大量削除 | `store_postgres.go` で区切って消す |
| 6-3 | タイムゾーン | なし（`systemd-analyze calendar` で計算させる） |
| 6-4 | 冪等性とリトライ | 少し |

### 6-1. 多重起動の防止（advisory lock）

ステップ2〜5で、BusyBoxのcrond以外（Ubuntuのcronは未確認）は、前の回が動いていても次の回を起動した。特にCloud Run JobsとECSは毎回別のマシンで動くので、`flock`（同じマシンの上のファイルのロック）では防げない。そこで、全員が共有しているDBに「実行中」の札を置く、PostgreSQLのadvisory lockを [cleanup.go](../day006/api/cleanup.go) に入れた。

```go
locked, unlock, err := tryAdvisoryLock(ctx, pool, cleanupLockKey)  // SELECT pg_try_advisory_lock($1)
if !locked {
    slog.Info("cleanup: 前の回が実行中のため、今回は何もしません", "skipped", true, ...)
    return 0
}
defer unlock()                                                      // SELECT pg_advisory_unlock($1)
```

- **待たない版（`pg_try_advisory_lock`）を使った**: 札が使われていれば、すぐ `false` が返る。消し残しは次の回が消すので、BusyBoxのcrondと同じ「その回は飛ばす」にした。待つ版（`pg_advisory_lock`）なら、systemdタイマーと同じ「終わるのを待ってから実行」になる
- **札は接続に結び付く**: セッション単位のadvisory lockは、取った接続のもの。接続プールは問い合わせのたびに別の接続を使うことがあるので、`pool.Acquire` で1本借りたまま、札を返すまで手放さない。別の接続から `pg_advisory_unlock` しても返せない
- **プロセスが落ちても札は残らない**: 接続が切れると、PostgreSQLが自動で札を返す
- **飛ばした時は終了コード0**: 失敗ではないので。代わりにログに `"skipped": true` を付け、「消すものがなかった（`deleted:0`）」と区別できるようにした（ステップ7で使う）

テーブルを90秒ロック（`LOCK TABLE links IN ACCESS EXCLUSIVE MODE`）して `DELETE` を待たせ、`docker compose run --rm --no-deps api cleanup` を2つのターミナルから数秒ずらして実行した:

| | 変更前 | 変更後 |
|---|---|---|
| 1つ目 | 60秒待って `context deadline exceeded` | 同じ（60秒待って失敗） |
| 2つ目 | **60秒待って失敗**（約54秒間、2つが同時に動いた） | **5ミリ秒で `skipped: true`**（コマンド全体で0.37秒） |

1つ目の実行中に `pg_locks` を見ると、`locktype = advisory`・`objid = 110001`（`cleanupLockKey`）・`granted = t` の行が1つあった。

- **advisory lockは「2つ目以降を止める」だけ**: 1つ目が遅い原因（ここではテーブルのロック）は解決しない。変わるのは、DBで待っている接続が積み上がらなくなること
- **flockとの使い分け**: 1台のマシンのcron・systemdタイマーなら、`flock -n /tmp/cleanup.lock api cleanup` でアプリを変えずに防げる。毎回別のマシンで動くクラウドの定期実行では、DBなどの共有している場所に札を置く必要がある

### 6-2. 大量削除（区切って消す）

1文の `DELETE` は全部消すか何も消さないかのどちらか（1つのトランザクション）なので、`api cleanup` の時間の上限（1分）を超えると、それまでに消した分も全部巻き戻る。次の回も同じだけかかってまた巻き戻るので、期限切れの行がいつまでも減らない。そこで、[store_postgres.go](../day006/api/store_postgres.go) の `DeleteExpired` を、件数を区切って消し、区切りごとに確定する形にした。

```sql
-- DELETE には LIMIT が書けないので、消す行のidを副問い合わせで選ぶ。消した件数が指定より少なくなるまで繰り返す
DELETE FROM links WHERE id IN (SELECT id FROM links WHERE expires_at <= now() LIMIT $1)
```

あわせて [cleanup.go](../day006/api/cleanup.go) に次を足した:

| 環境変数 | 既定値 | 意味 |
|---|---|---|
| `CLEANUP_TIMEOUT` | `1m` | 1回の実行の上限時間 |
| `CLEANUP_BATCH_SIZE` | `1000` | 1回の `DELETE` で消す件数。`0` で区切らない（今までの1文） |

ログには、失敗した時も `deleted`（失敗する前に確定した件数）を出す。`setup_ms`（DBへの接続とロックの取得にかかった時間）も出すようにした。

期限切れの行を100万件入れて、`docker compose run --rm --no-deps -e ... api cleanup` で試した:

| 設定 | 結果 |
|---|---|
| 区切らない・上限2秒 | 433msで100万件消せた（手元のPostgreSQLには軽い処理。1分を超えるには、この速さなら1億件以上が必要） |
| 区切らない・上限200ms | 時間切れ。`deleted:0` で、**100万件のまま1件も減らなかった** |
| 10000件ずつ・上限200ms | 時間切れでも10万件前後が消え、そのまま残った。もう一度実行すると、続きから消えた |
| 1000件ずつ・上限1分（既定） | 残りを全部消せた。1件あたりの時間は、1文で消した時の約4倍（88万件で1600ms） |

手元で1分を超える削除を作るのは大変なので、行の数を増やす代わりに、時間の上限の方を縮めて確かめた。

- **区切ると、時間切れでも前に進む**: 1文だと毎回巻き戻って、いつまでも終わらない。区切れば、途中で止まっても次の回が続きから消す
- **代償は全体の時間**: 区切るごとに問い合わせを往復し、消す行を探し直すので、全体では遅くなる（約4倍）。区切りの大きさは、「1回の時間の上限の中に収まる」と「往復の回数」の釣り合いで決める
- **区切って消しても、後の区切りが遅くなることはなかった**: psqlで10000件ずつの `DELETE` を10回続けると、1回あたり約16ミリ秒でほぼ一定だった（1回目だけ36ミリ秒）。100万件のほぼ全部が条件に合うので、実行計画はインデックスではなくテーブルを先頭から読む（Seq Scan）だった
- 同じ設定で、消せた件数が回によって2万〜11万件とぶれることがあった（200ミリ秒という短い窓の中のぶれ）。区切るごとの遅れ（上記）と、接続などの準備の時間のぶれ（`setup_ms` は13回とも4〜7ミリ秒）ではなかった。自動のVACUUM・ANALYZEとの重なりを疑ったが、再現できず、原因は特定できなかった

### 6-3. タイムゾーン（夏時間の切り替わり）

ここまでの定期実行はすべてUTCで書いた。現地の時刻で書くと、夏時間の切り替わりの日に「同じ時刻が2回ある」「その時刻がない」が起きる。切り替わりの日を待つ代わりに、systemdに次の実行の時刻を計算させた（`systemd-analyze calendar`）。

```bash
# ステップ2のイメージに tzdata を足した（Dockerのubuntuには /usr/share/zoneinfo がなく、America/New_York を解釈できなかった）
docker run --rm -e TZ=America/New_York day11-linux systemd-analyze calendar \
  --iterations 4 --base-time "2026-10-30 12:00 UTC" "*-*-* 01:30:00 America/New_York"
```

`--base-time` で「今」を切り替わりの日の少し前にずらし、`-e TZ=` で結果をニューヨーク時間で表示させた。

**秋（2026-11-01。2:00 EDT → 1:00 EST に戻り、1:00〜1:59が2回ある）: 「毎日1:30」**

| 実行 | ニューヨーク時間 | UTC | 前の回からの間隔 |
|---|---|---|---|
| 10/31 | 01:30 EDT | 05:30 | |
| 11/01 | 01:30 EDT（1回目の1:30） | 05:30 | 24時間 |
| 11/02 | 01:30 EST | 06:30 | 25時間 |

**春（2027-03-14。2:00 EST → 3:00 EDT に進み、2:00〜2:59がない）: 「毎日2:30」**

| 実行 | ニューヨーク時間 | UTC |
|---|---|---|
| 3/13 | 02:30 EST | 07:30 |
| 3/14 | **なし** | |
| 3/15 | 02:30 EDT | 06:30 |

**UTCで書いた場合（`*-*-* 05:30:00 UTC`）**: UTCでは毎日05:30（間隔は常に24時間）。ニューヨーク時間では、11/02から 01:30 → 00:30 に1時間ずれた。

- **systemdは、2回ある時刻は1回目だけ実行し、ない時刻はその日を飛ばす**。存在しない2:30を3:30などに移すことはなかった。「毎日1回」のつもりのバッチが、春の切り替わりの日だけ0回になる
- **扱いは実装ごとに違う**: ここで確かめたのはsystemdだけ。cronやクラウドのスケジューラーには、ない時刻の回を直後にずらして実行するものもあるので、使う実装ごとに確かめる必要がある
- **期限切れの掃除なら困らない**: 1日抜けても、次の回がまとめて消す。「毎日必ず1回」が必要な集計などは、UTCで書くか、夏時間のある地域では切り替わりが起きる深夜1〜3時ごろを避ける

### 6-4. 冪等性とリトライ（整理）

新しい実験はせず、ここまでの結果を整理した。

**冪等性（何度実行しても同じ結果になるか）**

- `DELETE FROM links WHERE expires_at <= now()` は、何度走っても壊れない。2回目は `deleted:0` になるだけ（ステップ1のテスト）。区切って消す形（6-2）でも同じ
- ただし、**処理そのものが冪等でも、記録や集計は冪等とは限らない**。ステップ2では、同じ時刻に2つのジョブが走り、削除は正しく終わったのに、「何件消したか」の記録は7件中3件しか残らなかった。「消した件数を別の表に足していく」ような処理を加えると、重なった時やり直した時に、数が狂う
- 冪等でない処理を足す時は、重ならないようにする（6-1のロック）か、同じ処理を2回しても結果が変わらない書き方（例: 足し算ではなく、日付ごとの行を上書きする）にする

**どの層でやり直すか（ここまでの結果）**

| 仕組み | アプリが失敗した時のやり直し |
|---|---|
| cron（ステップ2）・BusyBoxのcrond（ステップ4） | なし。次の定期実行まで待つ |
| systemdタイマー（ステップ3） | 既定ではなし（`Restart=on-failure` で設定できる。試していない） |
| Cloud Run Jobs（ステップ5） | `--max-retries`。待ち時間を延ばさず、すぐやり直した。DBが止まっている間は、回数の分だけDBへの接続が増えた |
| ECS（ステップ5） | なし（Step Functionsなどを挟む） |
| スケジューラー（Cloud Scheduler・EventBridge Scheduler）の再試行 | 起動の呼び出しが失敗した時だけ。アプリの失敗は対象外 |

**`api cleanup` の場合の結論**

- **アプリの中ではやり直さない。次の定期実行に任せる**: 削除が冪等で、重ならず（6-1）、途中まで確定する（6-2）ので、次の回がそのまま「やり直し」になる。DBが止まっている時にアプリの中でやり直しを重ねると、負荷を増やすだけになる（Cloud Run Jobsで見たとおり）
- **失敗は、やり直しで隠さず、検知する**: やり直しで一時的な失敗を隠すより、失敗が続いていることに気づける方が大事。ステップ7で、失敗と「走らなかった」をアラートにする
- **やり直すなら、間を空ける**: 1日1回のバッチのように、次の回まで待てない処理なら、スケジューラー側で回数を絞り、待ち時間をだんだん延ばしてやり直す。すぐに何度もやり直すと、止まっている相手に負荷をかけ続ける

## ステップ7: 失敗の検知（2026-10-11）

day010のLGTM（Collector経由）に、`api cleanup` の結果を送り、2つのアラートを作った。

| アラート | 捕まえるもの |
|---|---|
| 最後の実行が失敗 | DBにつながらない、削除に失敗した、など |
| 3分以上成功していない（デッドマンスイッチ） | cron・コンテナの停止、crontabの書き誤り、前の回が固まって毎回飛ばされている、など。ステップ2〜5で、どこにも記録が残らなかった種類の失敗 |

### 短命なプロセスのメトリクスは、ゲージにする

`api cleanup` は1回ごとに起動して数十ミリ秒で終わる。apiのように回数のカウンターを送ると、毎回新しいプロセスなので「1」を送るだけになり、Prometheusの `rate`・`increase`（値の増え方で回数を数える）で数えられない。そこで、最後の値を上書きするゲージを3つ記録し（[cleanup.go](../day006/api/cleanup.go) の `cleanupMetrics`）、終わる前に送り切る（定期的に送る間隔の60秒を待たない）。

| メトリクス（Prometheusでの名前） | 成功 | 失敗 | 飛ばした（前の回が実行中） |
|---|---|---|---|
| `cleanup_last_success_seconds`（最後に成功した時刻、Unix時間） | 今の時刻 | 記録しない | 記録しない |
| `cleanup_result`（1: 成功、0: 失敗） | 1 | 0 | 記録しない |
| `cleanup_deleted`（消した件数） | 件数 | それまでに確定した件数 | 記録しない |

飛ばした時に `last_success` を更新しないので、前の回が固まって飛ばされ続けると、「成功が途絶えた」としてデッドマンスイッチで気づける（7-3と同じ仕組みで鳴るので、実験は省いた）。

送り先は、[compose.cleanup.yaml](../day006/compose.cleanup.yaml) の `cleanup-cron` に、環境変数 `CLEANUP_OTLP_ENDPOINT` で渡す。LGTMなしで起動する時は空のままにすると、OTelが無効になる。

```bash
cd day006
export CLEANUP_OTLP_ENDPOINT=http://collector:4318
docker compose -f compose.yaml -f compose.otel.yaml -f compose.cleanup.yaml --profile cron up -d --build
```

アラートのルールは [otel/grafana/alerting.yaml](../day006/otel/grafana/alerting.yaml) の `day11-cleanup`:

| アラート | 式 | 鳴る条件 | データなし |
|---|---|---|---|
| 最後の実行が失敗 | `min(cleanup_result{service_name="cleanup"})` | 1未満が1分続いた | OK |
| 3分以上成功していない | `time() - max(cleanup_last_success_seconds{service_name="cleanup"})` | 180秒を超えた（すぐ鳴らす） | **Alerting** |

### 7-2. DBを止めた

最後の成功は02:56:00の実行。

| 時刻 | 出来事 | 最後の実行が失敗 | 3分以上成功していない |
|---|---|---|---|
| 02:57:13 | `cleanup_result` が0に | pending | inactive |
| 02:58:14 | 失敗が1分続いた | **firing** | inactive |
| 02:59:14 | 最後の成功から3分 | firing | **firing** |
| 03:05 | DBを戻した後の成功 | inactive | inactive |

失敗し続けると、2つとも鳴る。デッドマンスイッチは、DBを止めた時刻ではなく、**最後に成功した時刻**から数える。

### 7-3. `cleanup-cron` のコンテナを止めた（走らなかった）

最後の成功は03:10:00の実行。

| 時刻 | 最後の成功からの秒数 | 最後の実行が失敗 | 3分以上成功していない |
|---|---|---|---|
| 03:13:07 | 187 | inactive | inactive（次の評価を待っている） |
| 03:13:22 | 202 | inactive | **firing** |
| 03:15:08 | **データなし** | inactive | **firing のまま** |
| 03:21:13 | 13（起動し直した後） | inactive | inactive |

- **失敗の検知だけでは、走らなかったことに気づけない**: 最後の結果は「成功」のまま、新しい値が来なくなるだけなので、「最後の実行が失敗」は鳴らなかった
- **5分経つと、値そのものが消える**: Prometheusは、5分間新しい値が届かない系列を「もう無い」とみなす。03:15:00に、最後の成功からの秒数が計算できなくなった（データなし）。`noDataState: Alerting` にしたので鳴り続けた。day010のルールと同じ「データなしはOK」だったら、ここで鳴り止んで、止まったままのバッチに誰も気づかない
- `health` はデータなしの間も `ok` のままだった（`nodata` になると予想していた）。状態（`firing`）は期待どおり

### 気づいたこと

- **アラートは「スケジューラー」ではなく「バッチの結果」を見る**: ステップ5で、Cloud SchedulerもEventBridge Schedulerも、バッチが失敗しても「起動に成功した」としか知らなかった。ここでは、バッチ自身が結果を送り、それを見張った。cronでもクラウドでも、同じアラートがそのまま使える
- **「来ない」ことを見張るには、データなしの扱いを決める必要がある**: 普通のアラート（エラーの割合など）では、データなしは「何も起きていない」なのでOKにする。デッドマンスイッチでは、データなしこそが異常なので、逆にする
- **LGTMを作り直すと、起動直後はデータなしで鳴る**: `grafana/otel-lgtm` はデータを保存しないので、作り直した直後、最初の成功が届くまでは「3分以上成功していない」が鳴る。本番なら、データを保存するPrometheusを使い、作り直しの直後に鳴ることも想定しておく

## ステップ8: まとめ（2026-10-11）

### 定期実行の仕組みの比較

| | cron（Ubuntu） | systemdタイマー | BusyBoxのcrond（コンテナ） | シェルのループ（コンテナ） | ホストのcronから `compose run` | Actionsの `schedule` | Cloud Scheduler + Cloud Run Jobs | EventBridge Scheduler + ECS |
|---|---|---|---|---|---|---|---|---|
| 試したステップ | 2 | 3 | 4・7 | 4 | 4 | 5 | 5 | 5 |
| 環境変数 | `~/.bashrc` は読まれない。crontabの先頭に書く | `EnvironmentFile=`（rootだけが読めるファイルに分けられる） | コンテナの環境変数がそのまま渡る | そのまま渡る | ホストのcronの環境（macOSは `docker` が見つからなかった） | ワークフローの `env`・Secrets | `--set-secrets`（Secret Manager） | タスク定義の `secrets`（Secrets Manager） |
| 出力の行き先 | メール（MTAがなければ捨てる） | journald | `docker logs`（crond自身のログは `-d` で） | `docker logs` | 自分でリダイレクトしたファイルだけ（`--rm` でコンテナごと消える） | ワークフローのログ | Cloud Logging（重要度は `severity` を見る） | CloudWatch Logs（文字列のまま） |
| 失敗の記録 | **残らない**（`CMD (...)` の1行だけ） | `status=1/FAILURE`・`systemctl --failed` | ログだけ（コンテナは `Up` のまま） | ログだけ | リダイレクト先だけ | ワークフローの成否 | 実行ごとに ✔ / X | 終了コードだけ（`stopCode` は成功と同じ） |
| 時刻の正確さ | 毎分0秒 | 既定の `AccuracySec=1min` で最大1分ずれる（`1s` で毎分0秒） | 毎分0秒 | 起動した時刻が起点で、処理時間の分ずつずれる | 毎分0〜1.5秒（コンテナの起動の分） | **11時間で2回しか動かなかった** | 毎分 `:01〜:02` 秒。アプリが動くまで10〜20秒 | 毎分 `:16〜:17` 秒。アプリが動くまで30〜40秒 |
| 前の回が動いている時 | （試していない） | 終わった直後に次を実行 | その回を飛ばす | 重ならない（終わってから待つ） | （試していない） | （試していない） | **重ねて起動する** | **重ねて起動する** |
| 止めていた間の分 | 消える | `Persistent=true` なら起動時に1回だけ | （試していない） | 取り戻さない | （試していない） | （試していない） | 取り戻さない | 取り戻さない |
| アプリが失敗した時のやり直し | なし | `Restart=`（試していない） | なし | なし | なし | 手動で再実行 | `--max-retries`（すぐやり直す） | なし |

同じ「毎分 `api cleanup` を動かす」でも、失敗の残り方・重なった時・止めていた間の扱いが、仕組みごとにばらばらだった。

### バッチの側で決めたこと（ステップ1・6・7）

どの仕組みに載せても安全なように、`api cleanup` の側で次のようにした。

| 決めたこと | 理由 | ステップ |
|---|---|---|
| 期限切れの判定はAPIが行い、バッチは掃除するだけ | バッチが止まっても、期限切れのリンクにリダイレクトされない | 1 |
| 0件でも1行ログを出す。失敗したら終了コード1 | 「走ったが何もなかった」と「走らなかった」を区別する。終了コードは呼び出し元に失敗を伝える唯一の手段 | 1 |
| 時間の上限（1分） | DBが固まっても、次の回まで居座らない | 1 |
| advisory lockで、前の回が動いていたら何もしない | クラウドの仕組みは重ねて起動するので、全員が共有しているDBに「実行中」の札を置く | 6-1 |
| 件数で区切って消し、区切りごとに確定する | 時間切れでも途中まで進み、次の回が続きから消す | 6-2 |
| アプリの中ではやり直さず、次の定期実行に任せる | 削除が冪等で、重ならず、途中まで確定するので、次の回がそのままやり直しになる | 6-4 |
| 結果をゲージで送り、「失敗」と「成功が途絶えた（データなしも含む）」を見張る | 定期実行の仕組みは「起動した」ところまでしか知らないので、バッチの結果の方を見る | 7 |

### day11で分かったこと

- **定期実行の仕組みは「起動する」までしか責任を持たない**: cronは「走らせた」ことしか記録せず、Cloud SchedulerもEventBridge Schedulerも、バッチが失敗し続けていても「起動に成功した」を返した。成否はバッチ自身が残し、それを見張る必要がある。そして一番気づきにくいのは「走らなかった」で、これは記録が「来ない」ことを見張るしかない（デッドマンスイッチ）
- **出力を捨てると、失敗も捨てる**: `>/dev/null 2>&1` のcronジョブは、失敗しても成功と同じ見た目だった。day009のlogrotateの `postrotate` と同じ。ログの重要度も、送り先の決まり（journaldは `PRIORITY`、Cloud Loggingは `severity`）に合わせないと付かなかった
- **重なり・取りこぼし・タイムゾーンの扱いは、実装ごとに違う**: systemdは重ねず待つ、BusyBoxのcrondは飛ばす、クラウドは重ねる。夏時間の切り替わりの日に、systemdは存在しない時刻の回を飛ばした。仕組みに頼るより、バッチの側を「重ならない・何度走ってもよい・途中まで進む」にしておく方が、どこに載せても同じように動く
- **よく言われる落とし穴も、実装によっては起きない**: 「cronは `/usr/local/bin` を見つけない」はUbuntuでは起きず（`/etc/environment` がPAMで読まれる）、「コンテナでcronを使うと環境変数が渡らない」はBusyBoxのcrondでは起きなかった。覚えている話をそのまま信じず、使う実装で確かめる
- **クラウドの定期実行は、コンテナの起動の時間が見えてくる**: アプリの処理は数十ミリ秒なのに、Cloud Run Jobsは10〜20秒、ECSは30〜40秒かかった。1日1回のバッチなら気にならないが、間隔の短い処理には向かない
- **Actionsの `schedule` は、時刻に意味がある処理には使えない**: 5分ごとの予定が、11時間で2回しか動かなかった

### 振り返り

1日分としては多すぎた。ステップ1〜4（手元での定期実行）だけで他のdayの1日分あり、ステップ5（クラウド）・ステップ6（バッチの設計）・ステップ7（失敗の検知）はそれぞれ1日分の量があった。結果として、2026-10-04・09・10・11の4日に分けて進めた。途中、私（Claude）が先に実験してから結果を渡す進め方をして、理解が追いつかなかったので、ステップ5からは「先に手順を渡し、1つずつ一緒に実行する」形に変えた。こちらの方が、二度手間がなかった。

### 後片付け（2026-10-11）

- クラウド（GCP・AWS）のリソースは、ステップ5の最後に全部消した
- Actionsの `day11-schedule` は無効にした（ファイルは記録として残す）
- 手元: day006のコンテナは `docker compose ... stop` で止めた（ボリュームのデータは残る）。イメージ `day11-linux`・`day6-cleanup-cron`・`day6-cleanup-loop` と、golangci-lintのイメージは残っている。要らなければ `docker rmi` で消す

## 確かめたいこと（着手前に書いたもの）と結果

- cronで「手で実行すると動くのに、cronだと動かない」を実際に起こして、原因（環境変数・`PATH`・カレントディレクトリ・`%` の扱い）を切り分ける
  - → `~/.bashrc` の環境変数が読まれない、`~/bin` がPATHにない、`%` で行が切れる、カレントディレクトリはホーム、を確かめた。`/usr/local/bin` はUbuntuでは見つかった（ステップ2）
- 出力を捨てたcronジョブが失敗した時、どこにも痕跡が残らないこと（day9のpostrotateと同じ）。systemdタイマーならjournaldに残るか
  - → 痕跡は `CMD (...)` の1行だけで、成功と区別できなかった（ステップ2）。systemdタイマーは、アプリのログ・終了コード・ユニットの状態の3か所に残った（ステップ3）
- 多重起動が実際に起きる条件（処理時間 > 間隔）を作り、ロックの有無で結果がどう変わるか
  - → systemdは重ねず、BusyBoxのcrondは飛ばし、Cloud Run JobsとECSは重ねた（ステップ3〜5）。advisory lockを入れると、2つ目は5ミリ秒で `skipped` になった（ステップ6-1）。Ubuntuのcronは試していない
- 止まっていた間の実行分がどうなるか（cronは消える、`Persistent=true` は起動時に1回だけ走る、クラウドはどうか）
  - → 予想どおり。クラウド（Cloud Scheduler・EventBridge Scheduler）も取り戻さなかった（ステップ2・3・5）

## メモ

- 題材はday6のURL短縮サービス。day9のslogのJSONログ、day10のOTel + LGTMが前提（day10が終わっていなければ、ステップ7はログを `jq` で見る形に縮める）
- 他の題材候補（アイデアメモより）: GHCRの古いイメージの削除、day1トラッカーの日次集計
