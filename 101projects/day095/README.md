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
