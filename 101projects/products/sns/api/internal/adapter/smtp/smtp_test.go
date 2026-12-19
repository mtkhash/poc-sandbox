package smtp

import (
	"errors"
	"testing"
)

// 宛先の検査（day95）。断る値は、相手につなぐ前に ErrBadAddress で返る（Addr はつながらない先でよい）
func TestSendRejectsBadAddress(t *testing.T) {
	m := &Mailer{Addr: "127.0.0.1:1", From: "no-reply@sns.localhost"}
	for _, to := range []string{
		"a@b.test\r\nBcc: evil@x.test",
		"a@b.test\nBcc: evil@x.test",
		"Evil <a@b.test>",
		"a@b.test, c@d.test",
		"",
	} {
		if err := m.Send(to, "s", "b"); !errors.Is(err, ErrBadAddress) {
			t.Errorf("%q: %v", to, err)
		}
	}
	// 正しい宛先は検査を通り、つなぐ所で失敗する（ErrBadAddress ではない）
	if err := m.Send("a@b.test", "s", "b"); err == nil || errors.Is(err, ErrBadAddress) {
		t.Errorf("正しい宛先: %v", err)
	}
}
