# day95: SNS: メールを本番で届ける

SNS（`products/sns/`）のメールを、手元の Mailpit から Amazon SES で本物の宛先に送れるようにし、SPF・DKIM・DMARC と跳ね返り（bounce）・苦情を確かめる。ドメインは Route53 の `mtkhash.com`。SES は ap-northeast-1 の sandbox（認証済みの宛先と mailbox simulator にだけ送れる、1 日 200 通・毎秒 1 通）。

1=ドメインの認証と SMTP の切り替え、2=SPF・DKIM・DMARC、3=bounce と苦情、4=画面

## ステップ1: ドメインの認証と、Mailpit と SES の切り替え

- `aws sesv2 create-email-identity --email-identity mtkhash.com` で Easy DKIM の token を 3 つもらい、`<token>._domainkey.mtkhash.com` → `<token>.dkim.amazonses.com` の CNAME を Route53 に置いた（[lab/dkim-wait.sh](lab/dkim-wait.sh)）。置いてから SES が `SUCCESS` にするまで **43〜54 秒**（10 秒おきに確認）。DKIM が通ると、ドメインの identity も認証済みになり、`@mtkhash.com` から送れる
- SMTP の資格情報は、`ses:SendRawEmail` だけを許す IAM ユーザー（`ses:FromAddress` を `*@mtkhash.com` に限る）のアクセスキーから作る（秘密鍵を HMAC にかけた値で、キーそのものではない）
- Go の [smtp.Mailer](https://github.com/mtkhash/poc-sandbox/blob/day95/101projects/products/sns/api/internal/adapter/smtp/smtp.go) に `User`・`Pass` を足した。`SMTP_USER` があれば `PlainAuth` で名乗る。`net/smtp.SendMail` は相手が STARTTLS を出せば TLS に切り替え、`PlainAuth` は TLS でない相手（localhost 以外）には資格情報を渡さない。切り替えは環境変数だけ: `SMTP_ADDR=email-smtp.ap-northeast-1.amazonaws.com:587`・`SMTP_USER`・`SMTP_PASS`・`MAIL_FROM=no-reply@mtkhash.com`
- この設定で api を起こし、`success+…@simulator.amazonses.com` で登録すると、確認のメールが SES の `Send` に 1 通数えられた

1 通を渡す時間（[lab/sendtime](lab/sendtime/main.go)、Docker の同じネットワークから 10 回、中央値 ms）:

| 区切り | Mailpit | SES（587・STARTTLS・AUTH） |
|---|---|---|
| つなぐ＋EHLO | 2.4 | 46.9 |
| STARTTLS | — | 45.6 |
| AUTH | — | 26.3 |
| MAIL〜DATA の 250 | 13.5 | 194.2 |
| QUIT | 0.3 | 11.0 |
| 計 | **15.6** | **309.3**（約 20 倍） |

SES の遅さは往復の数（握手で 3 往復増える）より、DATA を受け付けて 250 を返すまでの約 190ms が大きい。Mailpit も DATA に 13ms かかる（受けたメールを保存してから返す）。Go の API はメールを応答の後に送る（`sendLater`）ので、登録の応答はこの 300ms を待たない。

## ステップ2: SPF・DKIM・DMARC

受け手は SES の受信にした（`inbox.mtkhash.com` の MX → 受信のルール → S3）。SES の受信は `Authentication-Results` に判定を書くだけで、`p=reject` でも受け取る。設定を変えながら送った（[lab/step2.sh](lab/step2.sh)）。送ってから S3 に置かれるまで 1〜3 秒。

| | mtkhash.com の DKIM の署名 | MAIL FROM | `_dmarc` | 付いた DKIM-Signature | spf（ドメイン） | dmarc |
|---|---|---|---|---|---|---|
| B | あり | 既定（`ap-northeast-1.amazonses.com`） | `p=reject` | mtkhash.com・amazonses.com | pass（amazonses.com） | **pass**（DKIM が揃う） |
| C | 止める | 既定 | `p=reject` | amazonses.com だけ | pass（amazonses.com） | **fail** |
| D | 止める | `bounce.mtkhash.com` | `p=reject` | amazonses.com だけ | pass（bounce.mtkhash.com） | **pass**（SPF が揃う） |
| E | 戻す | `bounce.mtkhash.com` | `p=reject` | mtkhash.com・amazonses.com | pass（bounce.mtkhash.com） | pass（両方が揃う） |
| A | （戻したが付かず） | `bounce.mtkhash.com` | なし | amazonses.com だけ | pass（bounce.mtkhash.com） | **none** |

- SPF は封筒の送り元（Return-Path）のドメインで調べるので、既定では `amazonses.com` として pass するが、From: の `mtkhash.com` とは揃わない。DMARC は「SPF か DKIM のどちらかが From: と同じ組織のドメインで pass」で通るので、既定の MAIL FROM でも DKIM があれば通り、DKIM がなければ落ちる（C）。Gmail なら C は `p=reject` で受け取られない
- SES は、署名の設定にかかわらず `d=amazonses.com` の署名も必ず付ける。これは From: と揃わないので、DMARC の助けにはならない
- 独自の MAIL FROM は、`bounce.mtkhash.com` に MX（`feedback-smtp.ap-northeast-1.amazonses.com`）と SPF の TXT（`v=spf1 include:amazonses.com -all`）を置いてから、SES が SUCCESS にするまで 64 秒。これで SPF も揃い、DKIM と SPF のどちらか片方が壊れても DMARC が通る（E）
- 署名を戻す設定は、送信サーバーごとにばらばらに効いた。戻して 30 秒後の E には署名があり、その約 2 分後の A（別の送信 IP）にはなく、約 5 分後に続けて送った 3 通には全部付いた。署名を止める・戻す・鍵を替えるのは、数分のあいだ混ざる前提で、DKIM だけに頼らず SPF も揃えておく
- `_dmarc` がないと、受け手は `dmarc=none`（方針がない）とし、From: を守る方針は何もない
- 最後の設定は E（DKIM あり・独自の MAIL FROM・`p=reject`）。Apple の中継のアドレス（`privaterelay.appleid.com`）に送るにも、送り元のドメインを Apple に登録し、SPF か DKIM を通すことが求められる（Apple でログインは Apple Developer Program がないので試していない）

## ステップ3: bounce と苦情

SES のドメインの知らせ（Bounce・Complaint）を Amazon SNS の topic に出し、SQS（RawMessageDelivery）に溜めた。手元の Go は外から呼べないので、webhook ではなく取りに行く。

mailbox simulator に 3 回ずつ送り、SES が受け付けた時刻（知らせの `mail.timestamp`）から SQS に入るまで（`SentTimestamp`）を測った（[lab/step3-latency.sh](lab/step3-latency.sh)）:

| 宛先 | 知らせ | 種類 | SQS まで |
|---|---|---|---|
| `bounce@` | Bounce | Permanent/General | 0.78〜0.88 秒 |
| `complaint@` | Complaint | abuse | 3.55〜4.82 秒 |
| `suppressionlist@` | Bounce | Permanent/General | 0.78〜0.81 秒 |

- simulator の bounce は、受け付けてすぐ SMTP の段階で断る（5.1.1）ので 1 秒かからない。苦情は、届いた後に受け手が報告する形を真似るので、数秒遅い
- 取り出しで 2 回つまずいた: SQS は 1 回の受け取りで全部を返すとは限らない（空が返っても、まだ残っている）。macOS の `seq 0` は「1 0」を出す

Go には、[mailfeedback](https://github.com/mtkhash/poc-sandbox/blob/day95/101projects/products/sns/api/internal/adapter/mailfeedback/mailfeedback.go) を足した（`MAIL_FEEDBACK_QUEUE` を付けた時だけ取りに行く）:

- 表 `mail_suppressions`（[025](https://github.com/mtkhash/poc-sandbox/blob/day95/101projects/products/sns/db/migrations/025_mail_suppressions.sql)）。Permanent の bounce と苦情だけを入れ、Transient（受信箱がいっぱい など）は止めない。苦情は bounce で上書きしない
- 送る前に表を見る Mailer で `smtp.Mailer` を包む。止めた宛先には送らず `ErrSuppressed` を返す。表が読めない時は送る（確認・リセットのメールを止めない方を選ぶ）
- 取りに行く係は long polling（20 秒）で受け、表に入れられた知らせだけを SQS から消す。資格情報は SMTP と同じ IAM ユーザーに `sqs:ReceiveMessage`・`DeleteMessage` だけを足した

`bounce+…@simulator` で登録すると、確認のメールの bounce が **1.92 秒**で表に入り、同じ宛先で 2 人目を登録した時の確認のメールは Go が送らなかった（ログに `止めた宛先（bounce）`）。`complaint+…@` では 4.87 秒で入った。SES のアカウントの suppression list（BOUNCE・COMPLAINT が有効）も別に効くが、それだけでは Go は送ったつもりのままになる。

## ステップ4: 画面で、届かない人を助ける

`GET /me/email` に `emailUndeliverable`・`pendingUndeliverable`（`bounce`・`complaint`）を足し、設定の画面で「〇〇には送れません（理由）。別のメールに変えてください」と出す。account のモジュールは `mail_suppressions` を知らないので、`account.Deps.MailStatus` に [mailfeedback](https://github.com/mtkhash/poc-sandbox/blob/day95/101projects/products/sns/api/internal/adapter/mailfeedback/mailfeedback.go) の `Store.Reason` を渡す。

Playwright で、登録の後に設定の画面のメールの欄を読んだ（[lab/step4-settings.mjs](lab/step4-settings.mjs)）:

| 宛先 | メールの欄 |
|---|---|
| `success@` で登録 | 確認待ち（届いたリンクを開いて…） |
| `bounce@` で登録 | 確認待ち: … には送れません（存在しないアドレスとして返ってきました） |
| `complaint@` で登録 | 確認待ち: … には送れません（迷惑メールとして報告されました） |
| `success@` で登録し、`bounce@` に変える | 確認待ち: … には送れません（存在しないアドレスとして返ってきました） |

不在の自動返信（`ooto@simulator`）は、SES から `Bounce/Transient/AutoReply` の知らせで届き、Go は止めなかった（Transient は止めない）。自動返信の本文は、SES が From: のアドレスに `MAILER-DAEMON@…amazonses.com` から転送した（`Auto-Submitted: auto-generated`。From: を `inbox.mtkhash.com` にして S3 で受けた）。`no-reply@mtkhash.com` は MX がないので、本番ではどこにも届かない。送り直しは、今の変更のフォームに同じアドレスを入れる形のままにした（名前ごとに続けて 3 回、その後は 10 分に 1 回）。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| DKIM の CNAME から認証まで | 43〜54 秒 |
| 1 通を渡す時間（Mailpit と SES） | 15.6ms と 309ms。SES は DATA の 250 までの 194ms が 6 割 |
| SPF・DKIM・DMARC の揃い | 既定の MAIL FROM では SPF が amazonses.com で揃わず、DKIM がなければ dmarc=fail。独自の MAIL FROM で SPF も揃う |
| DKIM を止めた時の署名 | `d=amazonses.com` の署名だけが残る。設定の変更は送信サーバーごとに数分ずれる |
| bounce・苦情の知らせの遅れ | SQS まで bounce 約 0.8 秒、苦情 3.6〜4.8 秒。Go の表に入るまで 1.92 秒・4.87 秒 |
| 止めた宛先に 2 通目を送らない | Go が送らない（`ErrSuppressed`）。画面で「送れません」と出す |
| 自動返信の扱い | `Bounce/Transient/AutoReply`。止めない |
| Apple でログイン | Apple Developer Program がないので試していない |

## 後片付け

受信の確かめに使った `inbox.mtkhash.com` の MX・SES の受信のルール・S3 のバケットは消した。本番で送るための SES の identity（mtkhash.com）・DKIM の CNAME・`bounce.mtkhash.com` の MX と SPF・`_dmarc`（`p=reject`）・Amazon SNS の topic と SQS（`sns-mail-feedback`）・IAM ユーザー（`sns-ses-smtp`。SES の送信と SQS の読み取りだけ）は残した。SMTP の資格情報はリポジトリに入れず、起動の時に環境変数で渡す。
