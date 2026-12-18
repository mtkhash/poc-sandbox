// Package smtp は、reset.Mailer・verify.Mailer を満たす（day35）。手元では Mailpit（受けるだけで、外には送らない）
package smtp

import (
	"mime"
	netsmtp "net/smtp"
	"strings"
)

type Mailer struct {
	Addr string // mailpit:1025
	From string
}

func (m *Mailer) Send(to, subject, body string) error {
	msg := "From: " + m.From + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + mime.QEncoding.Encode("UTF-8", subject) + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" + strings.ReplaceAll(body, "\n", "\r\n")
	return netsmtp.SendMail(m.Addr, nil, m.From, []string{to}, []byte(msg))
}
