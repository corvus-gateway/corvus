package signin

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

// One-time codes of two-step sign-in. An enrolment code is issued by an administrator
// in the console and handed to the user out of band: without it, whoever learns the
// initial password first could register their own authenticator. Recovery codes are
// shown once after enrolment and each signs in once instead of an authenticator code.
// Only keyed hashes (bound to the user) are stored.

const (
	// EnrollCodeTTL is how long an enrolment code can be used.
	EnrollCodeTTL = 7 * 24 * time.Hour
	// RecoveryCodes is the number of recovery codes issued at enrolment.
	RecoveryCodes = 8

	codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O, 1/I
)

func randomCode(groups, size int) string {
	b := make([]byte, groups*size)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	var sb strings.Builder
	for i, c := range b {
		if i > 0 && i%size == 0 {
			sb.WriteByte('-')
		}
		sb.WriteByte(codeAlphabet[int(c)%len(codeAlphabet)]) // 256 % 32 == 0: uniform
	}
	return sb.String()
}

// NewEnrollCode returns a new enrolment code (60 bits, e.g. "ABCD-EFGH-JKLM").
func NewEnrollCode() string { return randomCode(3, 4) }

// newRecoveryCode returns a new recovery code (50 bits, e.g. "ABCDE-FGHJK").
func newRecoveryCode() string { return randomCode(2, 5) }

// NormalizeCode upper-cases a typed code and drops spaces and dashes.
func NormalizeCode(c string) string {
	c = strings.ToUpper(c)
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '\t' {
			return -1
		}
		return r
	}, c)
}

// CodeHash is the stored form of a code of kind ("enroll" or "recovery") for user id.
func CodeHash(dataKey []byte, userID int64, kind, code string) string {
	k := hmac.New(sha256.New, dataKey)
	k.Write([]byte("corvus signin-code v1"))
	m := hmac.New(sha256.New, k.Sum(nil))
	m.Write([]byte(strconv.FormatInt(userID, 10) + "|" + kind + "|" + NormalizeCode(code)))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// ------------------------------------------------------------------ known devices

// Known devices: a browser that signed in to a login page gets a signed token (cookie
// set by the gateway). Its failed sign-ins are counted on their own, so neither the
// page's failure budget nor the lock of a user name caused by failures elsewhere keeps
// it out. It is no credential: the password, PIN and code are still required.
const deviceTTL = 30 * 24 * time.Hour

func (s *Service) deviceMAC(hostID int64, subject, id string, exp int64) string {
	k := hmac.New(sha256.New, s.DataKey)
	k.Write([]byte("corvus signin-device v1"))
	m := hmac.New(sha256.New, k.Sum(nil))
	m.Write([]byte(strconv.FormatInt(hostID, 10) + "|" + subject + "|" + id + "|" + strconv.FormatInt(exp, 10)))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// knownDevice returns the device id of tok when it was issued for this host and
// subject ("u:<name>" or "p:<pin version>") and has not expired.
func (s *Service) knownDevice(hostID int64, subject, tok string) (string, bool) {
	if len(s.DataKey) == 0 || tok == "" || len(tok) > 160 {
		return "", false
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 || len(parts[0]) != 32 {
		return "", false
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || s.now().Unix() > exp {
		return "", false
	}
	if !hmac.Equal([]byte(parts[2]), []byte(s.deviceMAC(hostID, subject, parts[0], exp))) {
		return "", false
	}
	return parts[0], true
}

// deviceToken returns a token for this browser (its id kept when it had a valid one).
func (s *Service) deviceToken(hostID int64, subject, id string) string {
	if len(s.DataKey) == 0 {
		return ""
	}
	if id == "" {
		b := make([]byte, 24)
		if _, err := rand.Read(b); err != nil {
			return ""
		}
		id = base64.RawURLEncoding.EncodeToString(b) // 32 characters
	}
	exp := s.now().Add(deviceTTL).Unix()
	return id + "." + strconv.FormatInt(exp, 10) + "." + s.deviceMAC(hostID, subject, id, exp)
}
