# day61: DB への接続のしかた

## ステータス

完了

アプリの `pgx.Connect()`・`sql.Open()` の1行が、どの通り道（Unix ソケット・TCP・TLS）で DB に繋がり、DSN の項目が何を変えるかを、PostgreSQL 17・MySQL 9.7 のコンテナと Cloud SQL で確かめる。使い捨ての実験なので `day061/` の中に置く。確かめ役は Go の [probe/](probe/)（pgx v5・go-sql-driver/mysql）。

## まとめ

```
DSN の host → ドライバーがソケットか TCP かを決める → サーバーは来た通り道で認証の方法を選ぶ
TLS は「暗号にする」と「相手が本物か」の2つ。後者は verify-ca / verify-full だけが担う
```

| 見るもの | 結果 |
|---|---|
| `localhost` の意味 | pgx・psql・go-sql-driver は TCP、mysql CLI だけソケット |
| 問い合わせ1回（`select 1`） | ソケット 49〜67µs・ループバック 72µs・別のコンテナ 76µs・Mac → Docker 0.3ms・Mac → 東京の Cloud SQL 9.8ms |
| 接続1回 | ソケット（trust）1.1ms・SCRAM で +0.9ms・TLS で +1.4ms・東京 75ms |
| 偽のサーバーにパスワードを渡すか | disable・prefer・require は渡す（prefer は2回）、verify-ca・verify-full は渡さない |
| 黙って壊れる DSN | MySQL の `loc` が書き手と読み手で違うと 9時間ずれる |

問い合わせでは、通り道の差は両側の処理に埋もれる。効くのは接続の重さ（問い合わせの 20〜40 回分）と、遠い DB の往復の数。安全の面では、既定の `sslmode=prefer` は偽のサーバーに平文でもパスワードを送り直すので、ネットワークをまたぐなら `verify-full`（無理なら `verify-ca` と、インスタンスごとの CA）を DSN に書く。

## 進め方

1=準備と、書き方ごとの通り道、2=ソケットと TCP の速さ、3=認証が通り道で変わる、4=TLS と sslmode、5=DSN の各項目、6=Cloud SQL（直・Auth Proxy・IAM 認証）、7=まとめ。

```bash
./step1.sh   # ほか step2〜6.sh。step4 の前に ./certs.sh で証明書を作る
```

[compose.yaml](compose.yaml) の pg は、ソケットのディレクトリを名前付きのボリューム `pgsock` にし、Go の確かめ役を `--network container:day61-pg-1 -v day61_pgsock:/var/run/postgresql` で同じ「マシン」に置いた。

## ステップ1: 書き方ごとの通り道

サーバー側の `inet_client_addr()`（PostgreSQL。ソケットなら NULL）と `performance_schema.threads.CONNECTION_TYPE`（MySQL）で確かめた。

| DSN の host | pgx | psql | mysql CLI | go-sql-driver |
|---|---|---|---|---|
| 書かない | ソケット | ソケット | Socket | TCP/IP（127.0.0.1） |
| `localhost` | TCP 127.0.0.1 | TCP 127.0.0.1 | **Socket** | TCP/IP |
| `127.0.0.1` | TCP | TCP | **SSL/TLS** | TCP/IP |
| ソケットのパス | ソケット | ソケット | ― | `unix(...)` で Socket |

- コンテナの `lo` は IPv6 が切れていて（`::1` は `cannot assign requested address`）、pgx は `localhost` で引いた住所を順に試して、黙って `127.0.0.1` に移る
- mysql CLI は既定で `ssl-mode=PREFERRED`、MySQL は起動の時に自己署名の証明書を自分で作るので、TCP にすると TLS になる。go-sql-driver の既定は `tls=false` で平文
- Mac のディレクトリ（Docker Desktop の virtiofs）にはソケットを置けない。`bind()` の後の `chmod` が `Invalid argument` で、PostgreSQL がその場所を捨てた（Mac から繋ぐと `connection refused`）

## ステップ2: ソケットと TCP の速さ

pgx で、繋いだままの `select 1` と、繋いで閉じることを1000回ずつ（3回の範囲、p50）。公式のイメージの `pg_hba.conf` は、ソケットと `127.0.0.1` が trust、それ以外が scram-sha-256。

| 通り道 | 問い合わせ | 接続 |
|---|---|---|
| ソケット（trust） | 49〜67µs | 1.09〜1.29ms |
| ループバック（trust） | 72µs | 1.48〜1.68ms |
| 別のコンテナ（SCRAM） | 75〜76µs | 2.79〜2.95ms |
| Mac → 公開ポート（SCRAM） | 306〜367µs | 4.78〜4.96ms |

ソケットの得は −8〜32% で、day17 の hello.php（約2割）より小さい。文の解析・実行・プロセスの切り替えが通り道より大きいため。veth とブリッジは同じカーネルの中なので +3〜4µs、桁が変わるのは VM をまたぐ Mac からの経路だけ。

## ステップ3: 認証が通り道で変わる

| 試したこと | 結果 |
|---|---|
| `local` を peer にし、uid 0 から `user=app` | `Peer authentication failed for user "app"` |
| 別のコンテナから `--user 999` で `user=postgres` | パスワードなしで通る（999 は pg のコンテナの postgres。alpine 側には名前がない） |
| ループバックを trust → scram-sha-256 | 接続 1.46〜1.53 → 2.36〜2.53ms（+約0.9ms） |
| MySQL に `'app'@'localhost'`（別のパスワード）を足す | ソケットは `'app'@'localhost'`、TCP は `'app'@'%'` になり、パスワードが通り道ごとに違う |

peer は相手の uid（`SO_PEERCRED`）を、サーバー側の `/etc/passwd` で名前に直す。ソケットのボリュームを分け合ったコンテナは、同じマシンの利用者として扱われる。ステップ2 の SCRAM の通り道の差（+1.3ms）は、SCRAM が約 0.9ms（クライアントの PBKDF2 4096 回の約 0.6ms と往復2回。サーバーは保存済みの鍵で HMAC を数回するだけ。[day62](../day062/README.md) ステップ2 で確かめた）、veth の往復の積み重ねが約 0.4ms。

## ステップ4: TLS と sslmode

[certs.sh](certs.sh) で手元の CA と `pg` の証明書を作り、PostgreSQL を `ssl=on` にした。偽のサーバー（[probe/fake.go](probe/fake.go)）は、別の CA の自己署名（名前は `pg`）で TLS を受け、`AuthenticationCleartextPassword` でパスワードを求める。

| sslmode | 本物 | 偽物 |
|---|---|---|
| disable | 平文 | パスワードを平文で渡す |
| prefer（既定） | TLSv1.3 | **TLS で渡し、切られると平文で繋ぎ直してもう一度渡す** |
| require | TLSv1.3 | TLS で渡す |
| verify-ca | TLSv1.3（別名 `db2` でも通る） | `certificate signed by unknown authority`、送る前に止まる |
| verify-full | TLSv1.3（`db2` は `certificate is valid for pg, not db2`） | `certificate is valid for pg, not fake`（Go の x509 は名前を先に見る） |

- 重さ（別のコンテナから、SCRAM あり、3回）: 接続 1.95〜2.0 → 3.36〜3.4ms（+1.4ms）、問い合わせ 73〜76 → 81〜83µs（+7µs）
- verify-ca は、同じ CA が出した証明書ならどのサーバーのものでも通る
- go-sql-driver: 既定は平文、`tls=true` は MySQL の自動の証明書に名前がなく `certificate is not valid for any names`、`skip-verify`・`preferred` は TLS（相手は確かめない）

## ステップ5: DSN の各項目

[probe/dsn.go](probe/dsn.go)。

| 項目 | 結果 |
|---|---|
| `parseTime`（MySQL）なし | `DATETIME` を `time.Time` に読むと `unsupported Scan, storing driver.Value type []uint8` |
| `loc=Asia/Tokyo` で書き `loc=UTC` で読む | 10:00 JST → 表の文字 `10:00:00` → 10:00 UTC。エラーなしで 9h ずれる |
| `charset=utf8`（= utf8mb3）で 🍣 | `Error 1366: Incorrect string value: '\xF0\x9F\x8D\xA3'`。今の既定は utf8mb4 |
| pgx の `connect_timeout` なし／2 | 届かない住所で context の 5s まで待つ／2s |
| `application_name` | `pg_stat_activity` に出る。名前のない app の接続は内部の `logical replication launcher` だった |
| `statement_timeout=100`（pgx は知らない項目をサーバーに送る） | `pg_sleep(1)` が 106ms で `57014` |

`DATETIME` は時差を持たないので、書く接続と読む接続の DSN がそろっていることだけが頼り。alpine には時差の表がなく、`loc=Asia/Tokyo` を開くには `time/tzdata` を埋める必要があった。

## ステップ6: Cloud SQL（直・Auth Proxy・IAM 認証）

東京の `db-f1-micro`（PostgreSQL 17、`--ssl-mode=ENCRYPTED_ONLY`、`cloudsql.iam_authentication=on`）に Mac から繋いだ（[step6.sh](step6.sh)）。

| 試したこと | 結果 |
|---|---|
| 承認済みネットワークなし | 時間切れ（断られもしない） |
| 自分の IP を許し、`sslmode=disable` | `pg_hba.conf rejects connection ... no encryption` |
| `verify-ca`／IP で `verify-full` | TLSv1.3／`cannot validate certificate for <IP>` |
| 速さ（100回、p50） | 直（verify-ca）: 問い合わせ 9.8ms・接続 75ms、proxy 越し: 8.6ms・64ms |
| proxy の1本目／2本目 | 169ms／127ms（プロセスの起動を含む） |
| proxy 越しをサーバーから見ると | ソケット（`inet_client_addr` が NULL）・TLS なし |
| IAM 認証（`gcloud sql generate-login-token`）／でたらめ | 通る／`Cloud SQL IAM user authentication failed`。`--auto-iam-authn` ならパスワードなし |

- proxy は、向こうの VM の上の受け手が mTLS をほどき、PostgreSQL へは同じマシンのソケットで渡す。暗号の区間は `pg_stat_ssl` に出ない。直より速いのは、`SSLRequest` の往復と SCRAM がないため
- サーバーの証明書の名前は `CN=<プロジェクト>:<インスタンス>` と、SAN の `….sql.goog`（Private Service Connect 用で、公開の DNS では引けない）。公開 IP では verify-ca までしか使えず、それを CA がインスタンスごと（`dnQualifier` が固有）であることで補う
- 東京の往復 9ms では、N+1 が1件あたり 9ms 効く

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| `localhost` はソケットか TCP か | クライアントによる。mysql CLI だけソケット、ほかは TCP（`::1` を試して黙って 127.0.0.1 へ） |
| ソケットは TCP よりどれだけ速いか | 問い合わせで −8〜32%（数〜20µs）。接続は trust の通り道なら −0.4ms |
| 通り道で認証はどう変わるか | `pg_hba` の `local`/`host` と MySQL の `'app'@'localhost'`/`'%'` で、別の方法・別の人になる |
| sslmode の段階の違い | 偽のサーバーにパスワードを渡さないのは verify-ca・verify-full だけ。prefer は平文で送り直す |
| TLS はどれだけ重いか | 接続 +1.4ms、問い合わせ +7µs |
| DSN の項目が何を変えるか | 振る舞い（`parseTime`・`loc`・`connect_timeout`）と、サーバーに渡す設定（`charset`・`application_name`・`statement_timeout`）。`loc` のずれはエラーにならない |
| マネージドの DB はどう繋ぐか | 直は承認済みネットワーク＋verify-ca、Auth Proxy は IAM の身元で mTLS（手元は平文・向こうはソケット）、IAM 認証は1時間のトークンをパスワードにする |

## 後片付け

Cloud SQL のインスタンスと IAM のユーザーは、インスタンスごと消した。`docker compose down -v` でコンテナとボリュームを消し、証明書（`certs/`）・バイナリ・`hostsock/` は `.gitignore` で残さない。
