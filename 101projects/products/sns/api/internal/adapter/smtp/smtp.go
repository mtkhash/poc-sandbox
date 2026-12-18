// Package smtp は、reset.Mailer・verify.Mailer を満たす（day35）。手元では Mailpit（受けるだけで、外には送らない）
// 本番は SES の SMTP（day95 ステップ1）。User があれば AUTH PLAIN で名乗る。SendMail は相手が STARTTLS を出せば TLS に切り替え、
// PlainAuth は TLS でない相手（localhost 以外）には資格情報を渡さない
package smtp

import (
	"mime"
	"net"
	netsmtp "net/smtp"
	"strings"
)

type Mailer struct {
	Addr string // mailpit:1025、本番は email-smtp.ap-northeast-1.amazonaws.com:587
	From string
	User string // 空なら認証なし（Mailpit）
	Pass string
}

func (m *Mailer) Send(to, subject, body string) error {
	msg := "From: " + m.From + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + mime.QEncoding.Encode("UTF-8", subject) + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" + strings.ReplaceAll(body, "\n", "\r\n")
	var auth netsmtp.Auth
	if m.User != "" {
		host, _, _ := net.SplitHostPort(m.Addr)
		auth = netsmtp.PlainAuth("", m.User, m.Pass, host)
	}
	return netsmtp.SendMail(m.Addr, auth, m.From, []string{to}, []byte(msg))
}
