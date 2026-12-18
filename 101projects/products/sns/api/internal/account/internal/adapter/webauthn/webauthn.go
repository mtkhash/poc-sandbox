// Package webauthn は、passkey.Ceremony を go-webauthn で満たす（day38 ステップ5）。
// 資格情報は webauthn.Credential の JSON をそのまま持ち、署名の回数の更新もこのライブラリに任せる
package webauthn

import (
	"encoding/json"
	"errors"

	"sns-api/internal/account/internal/core/passkey"

	gw "github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

type Ceremony struct{ wa *webauthn.WebAuthn }

// New は、RP ID（ドメイン。例 localhost）と、許すオリジン（例 http://localhost:8100）で作る。
// 署名の中のオリジンが、ここにないものなら断る（偽のサイトで作らせた署名を通さない）
func New(rpID, displayName string, origins []string) (*Ceremony, error) {
	wa, err := webauthn.New(&webauthn.Config{RPID: rpID, RPDisplayName: displayName, RPOrigins: origins})
	return &Ceremony{wa: wa}, err
}

type user struct {
	u     passkey.User
	creds []webauthn.Credential
}

func (u user) WebAuthnID() []byte                         { return u.u.ID[:] } // 16 バイトの利用者 ID。名前は変わりうるので使わない
func (u user) WebAuthnName() string                       { return u.u.Name }
func (u user) WebAuthnDisplayName() string                { return u.u.Name }
func (u user) WebAuthnCredentials() []webauthn.Credential { return u.creds }

func decode(blobs [][]byte) ([]webauthn.Credential, error) {
	out := make([]webauthn.Credential, 0, len(blobs))
	for _, b := range blobs {
		var c webauthn.Credential
		if err := json.Unmarshal(b, &c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (c *Ceremony) BeginRegistration(u passkey.User, existing [][]byte) ([]byte, []byte, error) {
	creds, err := decode(existing)
	if err != nil {
		return nil, nil, err
	}
	var exclude []gw.CredentialDescriptor
	for _, c := range creds {
		exclude = append(exclude, c.Descriptor())
	}
	creation, session, err := c.wa.BeginRegistration(user{u, creds},
		webauthn.WithResidentKeyRequirement(gw.ResidentKeyRequirementRequired), // ユーザー名を聞かないログインのため、端末に資格情報を残させる
		webauthn.WithAuthenticatorSelection(gw.AuthenticatorSelection{
			ResidentKey:      gw.ResidentKeyRequirementRequired,
			UserVerification: gw.VerificationRequired, // 端末で本人確認（指紋・PIN）をさせる。これが 2 要素目の代わり
		}),
		webauthn.WithExclusions(exclude))
	if err != nil {
		return nil, nil, err
	}
	return both(creation.Response, session)
}

func both(options any, session *webauthn.SessionData) ([]byte, []byte, error) {
	o, err := json.Marshal(options)
	if err != nil {
		return nil, nil, err
	}
	s, err := json.Marshal(session)
	return o, s, err
}

func (c *Ceremony) FinishRegistration(u passkey.User, session, response []byte) ([]byte, []byte, error) {
	var sd webauthn.SessionData
	if err := json.Unmarshal(session, &sd); err != nil {
		return nil, nil, err
	}
	parsed, err := gw.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return nil, nil, err
	}
	cred, err := c.wa.CreateCredential(user{u: u}, sd, parsed)
	if err != nil {
		return nil, nil, err
	}
	if !cred.Flags.UserVerified { // 本人確認なしで作られた資格情報は、パスワードの代わりにしない
		return nil, nil, errors.New("user verification missing")
	}
	b, err := json.Marshal(cred)
	return cred.ID, b, err
}

func (c *Ceremony) BeginLogin() ([]byte, []byte, error) {
	assertion, session, err := c.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(gw.VerificationRequired))
	if err != nil {
		return nil, nil, err
	}
	return both(assertion.Response, session)
}

func (c *Ceremony) FinishLogin(session, response []byte, lookup func([]byte) (passkey.User, []byte, error)) (passkey.Result, error) {
	var sd webauthn.SessionData
	if err := json.Unmarshal(session, &sd); err != nil {
		return passkey.Result{}, err
	}
	parsed, err := gw.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return passkey.Result{}, err
	}
	var found passkey.User
	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		u, blob, err := lookup(rawID)
		if err != nil {
			return nil, err
		}
		// 署名に入っているユーザーハンドルは、資格情報の持ち主と同じでなければならない
		if string(userHandle) != string(u.ID[:]) {
			return nil, errors.New("user handle mismatch")
		}
		creds, err := decode([][]byte{blob})
		if err != nil {
			return nil, err
		}
		found = u
		return user{u, creds}, nil
	}
	_, cred, err := c.wa.ValidatePasskeyLogin(handler, sd, parsed)
	if err != nil {
		return passkey.Result{}, err
	}
	b, err := json.Marshal(cred)
	return passkey.Result{User: found, CredID: cred.ID, Blob: b, Cloned: cred.Authenticator.CloneWarning}, err
}
