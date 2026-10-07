# day11: cron / バッチ処理（day6の期限切れリンクを定期削除する）

day6のURL短縮サービスに有効期限を追加し、**期限切れのリンクを消すバッチ**を題材に、定期実行の仕組みとバッチならではの設計を押さえる。Linuxの `cron` → systemdタイマー → コンテナ → マネージドな定期実行の順に、同じバッチを載せ替えて比べる。day9の「出力を捨てると失敗も捨てる」がcronで一番起きやすいので、失敗や「そもそも走らなかった」ことに気づける形にするところまでやる。

## ステータス

進行中（2026-10-04）: ステップ2（Linuxの `cron`）まで完了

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

## 確かめたいこと

- cronで「手で実行すると動くのに、cronだと動かない」を実際に起こして、原因（環境変数・`PATH`・カレントディレクトリ・`%` の扱い）を切り分ける
- 出力を捨てたcronジョブが失敗した時、どこにも痕跡が残らないこと（day9のpostrotateと同じ）。systemdタイマーならjournaldに残るか
- 多重起動が実際に起きる条件（処理時間 > 間隔）を作り、ロックの有無で結果がどう変わるか
- 止まっていた間の実行分がどうなるか（cronは消える、`Persistent=true` は起動時に1回だけ走る、クラウドはどうか）

## メモ

- 題材はday6のURL短縮サービス。day9のslogのJSONログ、day10のOTel + LGTMが前提（day10が終わっていなければ、ステップ7はログを `jq` で見る形に縮める）
- 他の題材候補（アイデアメモより）: GHCRの古いイメージの削除、day1トラッカーの日次集計
