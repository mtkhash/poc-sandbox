// Package smtp は、reset.Mailer・verify.Mailer を満たす（day35）。手元では Mailpit（受けるだけで、外には送らない）
// 本番は SES の SMTP（day95 ステップ1）。User があれば AUTH PLAIN で名乗る。SendMail は相手が STARTTLS を出せば TLS に切り替え、
// PlainAuth は TLS でない相手（localhost 以外）には資格情報を渡さない
package smtp

import (
	"errors"
	"mime"
	"net"
	"net/mail"
	netsmtp "net/smtp"
	"strings"
)

type Mailer struct {
	Addr string // mailpit:1025、本番は email-smtp.ap-northeast-1.amazonaws.com:587
	From string
	User string // 空なら認証なし（Mailpit）
	Pass string
}

// ErrBadAddress は、宛先が1つのアドレスとして読めない時（改行で行を足す、名前付き・複数の宛先など）
var ErrBadAddress = errors.New("smtp: 宛先が正しくない")

func (m *Mailer) Send(to, subject, body string) error {
	// 入口の仕様（pattern に \s なし）でも断っているが、ここでも1つの素のアドレスだけを通す（day95。CodeQL の go/email-injection）。
	// ParseAddress は改行を含む値を読めず、"名前 <a@b>" や "a@b, c@d" は Address が元の値と変わるので断る
	if a, err := mail.ParseAddress(to); err != nil || a.Address != to || a.Name != "" {
		return ErrBadAddress
	}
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
