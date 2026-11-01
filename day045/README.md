# day45: システムコールを覗く

## ステータス

完了

小さな Go の HTTP サーバーを Linux のコンテナで動かし、strace でシステムコールを見る。ファイルディスクリプタ・`epoll`・`Close()` を忘れた時の漏れを数字で確かめる。使い捨ての実験なので `day045/` の中に置く。

## まとめ

```
Go の1行 → ランタイムがシステムコールに変える → カーネルの fd の表に1行
ソケットは epoll にまとめて見張らせ、ファイル・Nanosleep はスレッドごとブロックする
```

| 見るもの | 結果 |
|---|---|
| 1リクエストのシステムコール | 接続を作ると 25回（`setsockopt` 5回など）、keep-alive なら 7回。最多は `futex` |
| fd の番号 | 空いている一番小さい番号。ファイル・ソケット・epoll が同じ表に並ぶ |
| 何もしない接続 1万本 | スレッド 10〜12・RSS 153 MB（1本 約15KB） |
| 1,000本から一斉に | `epoll_pwait` 1回で平均 111件（最大 128） |
| 100本同時のスレッド | `time.Sleep` は 12 のまま、`Nanosleep` は 104 |
| `Close` 忘れ（上限 1024） | サーバーの `os.Open` は 1,016回、クライアントの `Body.Close` は 1,018回で `too many open files` |

ソケットを待つだけならスレッドは増えず、接続を使い回すほど OS への頼み事は減る。fd は GC から見えない資源なので、finalizer では守れない。`defer Close()` と、クライアントのタイムアウトが要る。

## 進め方

1=1リクエストのシステムコールを数える、2=ファイルディスクリプタの番号と中身、3=`epoll`（同時接続とスレッド）、4=`Close()` を忘れた時の漏れ、5=まとめ。

Mac の dtruss は SIP を切らないと動かないので、Debian のコンテナに strace を入れ、`cap_add: [SYS_PTRACE]` で動かす。Go 1.27.1 で Linux/arm64 向けにビルドし、`./bin` をマウントする。

```sh
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin/server ./server
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin/client ./client
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin/conns ./conns
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin/leak ./leak
docker compose up -d --build
docker compose exec lab ./step1.sh
docker compose exec lab ./step2.sh
docker compose exec lab ./step3.sh
docker compose exec lab ./step4.sh
```

## ステップ1: 1リクエストのシステムコールを数える

[server/main.go](server/main.go)（`hello` を返すだけ）を `strace -f` で起動し、curl で1回叩いた。[client/main.go](client/main.go) で 1000 回ずつ流し、`strace -c -f -p` で集計した（[step1.sh](step1.sh)）。

| | 予想 | 結果 |
|---|---|---|
| fd の番号 | 受付 3・epoll 4・eventfd 5・接続 6 | 受付 4・接続 5・epoll 6・eventfd 7 |
| 1リクエスト（接続ごと） | 約15回 | 25回（curl の1回目は 39回） |
| 1リクエスト（keep-alive） | — | 7回 |
| 一番多い種類 | `futex` か `epoll_wait` | `futex`（接続ごとで 6.8回、keep-alive で 2.4回） |

1000 回の内訳（1リクエストあたり）:

| | 接続ごと | keep-alive |
|---|---|---|
| `futex`（スレッドを寝かせる・起こす） | 6.8 | 2.4 |
| `epoll_pwait` | 3.1 | 1.8 |
| `nanosleep`（sysmon。時間で回る） | 1.5 | 0.6 |
| `setsockopt` | 5 | 0 |
| `accept4`（半分は `EAGAIN`） | 2 | 0 |
| `epoll_ctl`（ADD と DEL） | 2 | 0 |
| `getsockname`・`close` | 1・1 | 0・0 |
| `read`・`write` | 1.2・1 | 1.2・1 |
| 合計 | 24.7 | 7.1 |
| 1リクエストの時間（strace なし → あり） | 141 → 1202 µs | 86 → 304 µs |

- fd 3 は `/sys/fs/cgroup/cpu.max`。Go はコンテナの CPU の上限に合わせて GOMAXPROCS を決め、開いたまま時々 `pread64` で読み直す。受付は 4。起動時に IPv6 が使えるかを試すソケット（5）を閉じたので、接続は空いている一番小さい 5 をもらい、epoll・eventfd は 6・7 になった
- 欠かせない `accept4`・`read`・`write`・`close` の4回に対し、接続を作るたびに `setsockopt` 5回（TCP_NODELAY・keepalive の4つの値）・`epoll_ctl` の ADD/DEL・空振りの `accept4` が付く。keep-alive ではこれが消え、`read`・`write` と待ち・起こしだけになり、時間も 141 → 86 µs
- 一番多いのは読み書きではなく `futex`。ネットワークを待つスレッド（`epoll_pwait`）と、ハンドラを動かすスレッドが別で、受け渡すたびに起こしている
- strace は1回ごとにプロセスを止めるので、接続ごとで 8.5 倍、keep-alive で 3.5 倍遅くなった。本番で常に貼り付けるものではない

## ステップ2: ファイルディスクリプタの番号と中身

サーバーに `/file`（`os.Open("data.txt")` → `io.Copy` → `defer f.Close()`、1KB）を足した。bash の `exec 10<>/dev/tcp/127.0.0.1/8080` で接続を開いたまま `/proc/<PID>/fd` を見て、`/file` の1回を strace で見た（[step2.sh](step2.sh)）。

| | 予想 | 結果 |
|---|---|---|
| 3本つないだ時の接続の fd | 5・8・9 | 5・8・9 |
| 8 を切った後の新しい接続 | 8 | 8（ソケットの inode は別物） |
| `/file` 1回のファイルまわり | 約6回 | 10回（`openat`・`fcntl` 4回・`epoll_ctl` の EPERM・`read` 3回・`close`） |
| fd の上限 | 1,048,576 | 1,048,576（軟・硬とも） |

```
0 /dev/null  1,2 pipe  3 cpu.max  4 socket(受付)  5 socket  6 eventpoll  7 eventfd  8 socket  9 socket
```

- ファイルもソケットも epoll も同じ表に並び、番号は空いている一番小さいもの。番号は使い回されるので、閉じた後の番号を持ち続けると別の接続を触ることになる
- Go は開いたファイルもノンブロッキングにして epoll に足そうとし、普通のファイルは `EPERM` で断られる。断られるとブロッキングに戻し（`fcntl` の4回はこの切り替え）、普通の `read` で読む
- `read` は 512・512・0（終わり）の3回。最初の 512 は、net/http が Content-Type を決めるために先頭を読む分。書き込みはヘッダー＋前半と後半の2回

## ステップ3: `epoll`（同時接続とスレッド）

サーバーに `/sleep`（`time.Sleep(1s)`）と `/block`（`syscall.Nanosleep(1s)`）を足した。[conns/main.go](conns/main.go) で (a) 何もしない接続を持ち続ける、(b) 1,000 本から一斉に GET、(c) 100 本同時に叩く（[step3.sh](step3.sh)）。2回流して値はほぼ同じ。

| | 予想 | 結果 |
|---|---|---|
| (a) 10,000 本でのスレッド | 変わらない（5〜8） | 5 → 10〜12 |
| (a) RSS | 1本 約10KB、+100MB | 1本 約15KB、6 → 153 MB |
| (b) `epoll_pwait` 1回あたりの知らせ | 平均 5件 | 平均 111件・最大 128（18回で 2,000件） |
| (c) `/sleep` 100本同時のスレッド | 変わらない | 12 のまま |
| (c) `/block` 100本同時のスレッド | 約100 | 104 |

- 1万本の接続を、スレッド 10 本ほどで持てた。待っているソケットは epoll の網に入っているだけで、スレッドを使わない。メモリは goroutine のスタックと読み込みのバッファで1本 約15KB
- (b) は 1,000 本の GET（`EPOLLIN`）と、クライアントが閉じた知らせ（`EPOLLRDHUP`）で 2,000件。Go は1回の `epoll_pwait` で最大 128件を受け取るので、一斉に来るほどまとめて受け取れる。1,000件の返事に 113 ms
- `time.Sleep` はランタイムの中で goroutine を寝かせるだけでスレッドは要らない。`Nanosleep` はスレッドごとカーネルで止まるので、ランタイムは残りを回すために新しいスレッドを作り、同時の数だけ増えた。ブロックするシステムコール（cgo・普通のファイルの読み書きも同じ）は 1本に1スレッドになる
- 一度増えたスレッド（104）と RSS（163 MB）は、終わった直後には減らなかった

## ステップ4: `Close()` を忘れた時の漏れ

`ulimit -n 1024`（軟・硬とも）で動かし、[leak/main.go](leak/main.go) で 3,000 回ずつ叩いた（[step4.sh](step4.sh)）。(a) はサーバーに足した `/leak`（`os.Open` して `Close` しない）を keep-alive の1本で叩く。(b) はクライアントで `http.Get` の Body を読まず閉じない。(c) は `defer Close()` ありの `/file` と、Body を読んで閉じるクライアント。

| | 予想 | 結果 |
|---|---|---|
| (a) `/leak`（GC あり） | のこぎり型で上限に届かず、エラーなし | 1,016回で上限。1,500〜1,750回の間の GC で 214 に戻り、また上限へ。500 が 968件 |
| (a') `/leak`（`GOGC=off`） | 約1,016回目から 500 | 1,016件の 200 の後、残り 1,984件が 500 |
| (b) `Body.Close` 忘れ | 1回ごとに fd +1・goroutine +2、約1,020回で dial のエラー | 1回ごとに fd +1・goroutine +2、1,018件の後 `dial tcp: socket: too many open files` が 1,982件 |
| (c) `defer Close()` あり | fd は一定 | サーバー・クライアントとも fd 8 のまま、3,000件とも 200 |

- (a) のエラーは `open data.txt: too many open files`（`EMFILE`）。`os.File` は GC の finalizer で閉じられるが、GC はヒープの増え方で動き、fd の数では動かない。1回 1KB ほどしか確保しないので、上限に当たってから 500〜700回ほど GC が来なかった
- (b) は Body を閉じないと接続がプールに戻らず、毎回新しい接続を作る。接続は Transport の読み書きの goroutine 2つが握るので GC でも戻らない。上限に当たると `/proc/self/fd` を開くこともできなくなった（fd が 0 と出る）
- 最初、サーバーも上限 1024 で (b) を流したら、先にサーバーが上限に当たって `accept4: too many open files; retrying in 1s` を出し続けた。カーネルは接続を受け付け待ちの列に入れるのでクライアントの dial は通り、既定の `http.Client` にタイムアウトがないため、クライアントは応答を待ったまま止まった

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 1リクエストで OS に何回頼むか | 接続ごとで 25回、keep-alive で 7回。読み書きより待ち・起こし（`futex`）が多い |
| fd はどう番号が付き、何が並ぶか | 空いている一番小さい番号。cgroup の `cpu.max`・受付・接続・epoll・eventfd が並ぶ |
| `epoll` で同時接続を増やすとスレッドはどうなるか | 1万本でもスレッド 10〜12。ブロックするシステムコールだけは同時の数だけ増える |
| `defer Close()` を忘れると何が起きるか | 約1,000回で `too many open files`。GC はメモリの増え方でしか動かず、fd を守れない |

## 後片付け

`docker compose down --rmi local` でコンテナとイメージを消した。`bin/` は `.gitignore` で残さない。
