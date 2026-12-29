// Package signin checks the credentials entered on the login page in front of proxy hosts
// (#294). The gateway never sees password hashes or TOTP secrets: it forwards the login
// form to this service over a Unix socket that only the gateway can reach, and signs its
// own session cookie when the answer is "ok".
package signin

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"corvus/control/internal/auth"
	"corvus/control/internal/seal"
	"corvus/control/internal/store"
	"corvus/control/internal/validate"
)

// Results of a sign-in attempt.
const (
	ResultOK          = "ok"          // signed in: the gateway issues a session
	ResultFail        = "fail"        // wrong name, password, PIN or code (never says which)
	ResultTOTP        = "totp"        // password accepted, ask for the authenticator code
	ResultEnroll      = "enroll"      // password accepted, two-step required but not set up: show the QR
	ResultLimited     = "limited"     // too many failures from this client or for this user
	ResultUnavailable = "unavailable" // the host has no login page (any more)
)

const (
	stepTTL      = 5 * time.Minute
	stepAttempts = 5
	maxSteps     = 10000
	issuer       = "Corvus"
)

// Request is what the gateway sends for one form submission. Client is the visitor's
// address as the gateway sees it (IPv4, or the IPv6 /64), used for rate limiting.
type Request struct {
	HostID   int64  `json:"host_id"`
	Host     string `json:"host"` // the host name the visitor used (shown in the authenticator app)
	Client   string `json:"client"`
	Username string `json:"username"`
	Secret   string `json:"secret"` // password or PIN
	Step     string `json:"step"`   // second stage: the token from a "totp"/"enroll" answer
	Code     string `json:"code"`   // second stage: the authenticator code
	// second stage: the enrolment code issued by an administrator (enrolment), or a
	// recovery code instead of Code (sign-in)
	EnrollCode string `json:"enroll_code,omitempty"`
	Recovery   string `json:"recovery,omitempty"`
	Device     string `json:"device,omitempty"` // the known-device cookie of the login page

	// Op "logout": the gateway verified a session cookie and ends it (SID until Exp).
	Op  string `json:"op,omitempty"`
	SID string `json:"sid,omitempty"`
	Exp int64  `json:"exp,omitempty"`
}

// Response is the answer to the gateway.
type Response struct {
	Result     string `json:"result"`
	UserID     int64  `json:"user_id,omitempty"` // 0 for PIN sign-ins
	User       string `json:"user,omitempty"`
	Version    int    `json:"version,omitempty"` // session version to put into the cookie
	Hours      int    `json:"hours,omitempty"`   // session lifetime
	PassUser   bool   `json:"pass_user,omitempty"`
	Step       string `json:"step,omitempty"`
	QRPNG      string `json:"qr_png,omitempty"`      // enroll: data: URL of the otpauth QR code
	KeyText    string `json:"key,omitempty"`         // enroll: the secret for manual entry
	EnrollCode bool   `json:"enroll_code,omitempty"` // enroll: the enrolment code is required
	RetryAfter int    `json:"retry_after,omitempty"` // limited: seconds
	// ok: the known-device token for the gateway to keep in a cookie
	Device string `json:"device,omitempty"`
	// ok after enrolment: the recovery codes, to show once
	Recovery []string `json:"recovery,omitempty"`
	// Event is what happened, for the access log and statistics (gateway side).
	Event string `json:"event"`
}

// Store is the part of the store the service needs.
type Store interface {
	ProxyHostByID(ctx context.Context, id int64) (*store.ProxyHost, error)
	SigninUserByName(ctx context.Context, name string) (*store.SigninUser, error)
	SigninUserByID(ctx context.Context, id int64) (*store.SigninUser, error)
	TouchSigninUser(ctx context.Context, id int64) error
	ClaimSigninTOTPStep(ctx context.Context, userID, step int64) (bool, error)
	CompleteSigninEnrollment(ctx context.Context, userID int64, secret, enrollHash string, recovery []string) (bool, error)
	UseSigninRecoveryCode(ctx context.Context, userID int64, hash string) (bool, error)
	RevokeSigninSession(ctx context.Context, sid string, hostID int64, expires time.Time) error
	Audit(ctx context.Context, userID *int64, action, target string, detail any, ip string) error
}

// Service answers sign-in attempts.
type Service struct {
	Store   Store
	DataKey []byte
	IP      *auth.Limiter // attempts per client address
	Account *auth.Limiter // attempts per user name (per known device: on their own)
	Host    *Budget       // attempts per login page from browsers not known to it
	// MaxHashing bounds the password checks (bcrypt) running at once, so a flood of
	// sign-ins cannot take all CPUs (default: half of them, at least one).
	MaxHashing int
	// Revoked is called after a session was signed out (push the state to the gateway).
	Revoked func()
	Now     func() time.Time

	mu    sync.Mutex
	steps map[string]*pending

	hashOnce sync.Once
	hashing  chan struct{}
	stats    stats
}

// hashWait (a variable for tests) is how long a sign-in waits for a free password check before it is
// answered "limited" (the gateway waits up to 20 s for an answer).
var hashWait = 3 * time.Second

type pending struct {
	hostID   int64
	userID   int64
	enroll   string // the new TOTP secret while enrolling (not stored yet)
	device   string // known-device id of the browser ("" = none)
	expires  time.Time
	attempts int
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Handler serves POST /v1/signin (JSON). It must only be reachable by the gateway.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/signin", func(w http.ResponseWriter, r *http.Request) {
		var in Request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
		if err := dec.Decode(&in); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		out, err := s.SignIn(r.Context(), in)
		if err != nil {
			slog.Error("sign-in", "host", in.HostID, "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	return mux
}

func limitedFor(d time.Duration) Response {
	return Response{Result: ResultLimited, RetryAfter: max(1, int(math.Ceil(d.Seconds()))), Event: "login_limited"}
}

// checkHash runs a bcrypt check (hash "" = the dummy check against user enumeration)
// within the bound on concurrent checks. busy: no check slot became free in time.
func (s *Service) checkHash(ctx context.Context, hash, secret string, dummy bool) (ok, busy bool) {
	s.hashOnce.Do(func() {
		n := s.MaxHashing
		if n <= 0 {
			n = max(1, runtime.NumCPU()/2)
		}
		s.hashing = make(chan struct{}, n)
	})
	t := time.NewTimer(hashWait)
	defer t.Stop()
	select {
	case s.hashing <- struct{}{}:
	case <-t.C:
		return false, true
	case <-ctx.Done():
		return false, true
	}
	defer func() { <-s.hashing }()
	if dummy {
		return auth.CheckPasswordOrDummy(hash, secret), false
	}
	return hash != "" && auth.CheckPassword(hash, secret), false
}

// failed records a failed or refused sign-in of host h (alert statistics).
func (s *Service) failed(h *store.ProxyHost, name string) {
	label := hostLabel(name, h)
	s.stats.fail(h.ID, label, s.now())
}

// SignIn checks one submission of the login form. Every attempt is counted against
// the client before anything is checked, and given back when the credentials were
// right, so parallel requests cannot get more guesses than the limit.
func (s *Service) SignIn(ctx context.Context, in Request) (Response, error) {
	h, err := s.Store.ProxyHostByID(ctx, in.HostID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !h.Login.Enabled) {
		return Response{Result: ResultUnavailable, Event: "login_unavailable"}, nil
	}
	if err != nil {
		return Response{}, err
	}
	if in.Op == "logout" {
		return s.logout(ctx, h, in)
	}
	ipKey := "ip:" + in.Client
	if ok, d := s.IP.AllowFor(ipKey); !ok {
		s.failed(h, in.Host)
		return limitedFor(d), nil
	}
	if in.Step != "" {
		return s.secondFactor(ctx, h, in, ipKey)
	}
	if h.Login.Mode == store.LoginPIN {
		return s.pin(ctx, h, in, ipKey)
	}

	name := strings.ToLower(strings.TrimSpace(in.Username))
	acctKey := "user:" + name
	dev, known := s.knownDevice(h.ID, "u:"+name, in.Device)
	if known {
		acctKey += "|dev:" + dev // its own count: a lock caused elsewhere does not apply
	} else if ok, d := s.Host.Allow(h.ID, s.now()); !ok {
		s.failed(h, in.Host)
		return limitedFor(d), nil
	}
	if name != "" {
		if ok, d := s.Account.AllowFor(acctKey); !ok {
			if !known {
				s.Host.Refund(h.ID)
			}
			s.failed(h, in.Host)
			return limitedFor(d), nil // still counts against the client
		}
	}
	refund := func() {
		s.IP.Refund(ipKey)
		if !known {
			s.Host.Refund(h.ID)
		}
		if name != "" {
			s.Account.Refund(acctKey)
		}
	}
	u, err := s.Store.SigninUserByName(ctx, name)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		refund()
		return Response{}, err
	}
	hash := ""
	if u != nil && u.Enabled && allowed(h, u) {
		hash = u.PasswordHash
	}
	ok, busy := s.checkHash(ctx, hash, in.Secret, true)
	if busy {
		refund()
		return limitedFor(5 * time.Second), nil
	}
	if !ok {
		s.failed(h, in.Host)
		return Response{Result: ResultFail, Event: "login_failed"}, nil
	}
	// the password is right: the attempt was no failure (the second step counts its own)
	refund()
	if !u.TOTPRequired {
		return s.success(ctx, h, u, ipKey, acctKey, dev, nil)
	}
	p := &pending{hostID: h.ID, userID: u.ID, device: dev, expires: s.now().Add(stepTTL)}
	if u.TOTPSecret == "" {
		p.enroll = auth.NewTOTPSecret()
		uri := auth.TOTPURL(issuer, u.Username+"@"+hostLabel(in.Host, h), p.enroll)
		png, err := qrcode.Encode(uri, qrcode.Medium, 256)
		if err != nil {
			return Response{}, err
		}
		tok := s.put(p)
		return Response{Result: ResultEnroll, Step: tok, KeyText: p.enroll, EnrollCode: u.EnrollHash != "", Event: "login_enroll",
			QRPNG: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)}, nil
	}
	return Response{Result: ResultTOTP, Step: s.put(p), Event: "login_totp"}, nil
}

// pin checks the shared PIN of a login page.
func (s *Service) pin(ctx context.Context, h *store.ProxyHost, in Request, ipKey string) (Response, error) {
	subject := "p:" + strconv.Itoa(h.Login.PINVersion) // a new PIN: no browser is known yet
	dev, known := s.knownDevice(h.ID, subject, in.Device)
	devKey := "pin:" + strconv.FormatInt(h.ID, 10) + "|dev:" + dev
	if known {
		if ok, d := s.Account.AllowFor(devKey); !ok {
			s.failed(h, in.Host)
			return limitedFor(d), nil
		}
	} else if ok, d := s.Host.Allow(h.ID, s.now()); !ok {
		s.failed(h, in.Host)
		return limitedFor(d), nil
	}
	ok, busy := s.checkHash(ctx, h.Login.PINHash, in.Secret, false)
	if busy {
		s.IP.Refund(ipKey)
		if known {
			s.Account.Refund(devKey)
		} else {
			s.Host.Refund(h.ID)
		}
		return limitedFor(5 * time.Second), nil
	}
	if !ok {
		s.failed(h, in.Host)
		return Response{Result: ResultFail, Event: "login_failed"}, nil
	}
	s.IP.Refund(ipKey)
	if known {
		s.Account.Reset(devKey)
	} else {
		s.Host.Refund(h.ID)
	}
	return Response{Result: ResultOK, Version: h.Login.PINVersion, Hours: h.Login.SessionHours, Event: "login_succeeded",
		Device: s.deviceToken(h.ID, subject, dev)}, nil
}

func (s *Service) secondFactor(ctx context.Context, h *store.ProxyHost, in Request, ipKey string) (Response, error) {
	p := s.takeAttempt(in.Step, h.ID)
	if p == nil {
		s.failed(h, in.Host)
		return Response{Result: ResultFail, Event: "login_failed"}, nil
	}
	u, err := s.Store.SigninUserByID(ctx, p.userID)
	if errors.Is(err, store.ErrNotFound) {
		s.drop(in.Step)
		return Response{Result: ResultFail, Event: "login_failed"}, nil
	}
	if err != nil {
		s.IP.Refund(ipKey)
		s.refundAttempt(in.Step)
		return Response{}, err
	}
	acctKey := "user:" + u.Username
	if p.device != "" {
		acctKey += "|dev:" + p.device
	}
	if !u.Enabled || !allowed(h, u) {
		s.drop(in.Step)
		return Response{Result: ResultFail, Event: "login_failed"}, nil
	}
	if ok, d := s.Account.AllowFor(acctKey); !ok {
		s.refundAttempt(in.Step)
		s.failed(h, in.Host)
		return limitedFor(d), nil
	}
	ok, recovery, err := s.checkSecond(ctx, u, p, in)
	if err != nil {
		s.IP.Refund(ipKey)
		s.Account.Refund(acctKey)
		s.refundAttempt(in.Step)
		return Response{}, err
	}
	if !ok {
		s.failed(h, in.Host)
		if !s.finishFailedAttempt(in.Step) {
			return Response{Result: ResultFail, Event: "login_failed"}, nil
		}
		// keep the step: the visitor may retype the code
		r := Response{Result: ResultTOTP, Step: in.Step, Event: "login_failed"}
		if p.enroll != "" {
			r.Result, r.KeyText, r.EnrollCode = ResultEnroll, p.enroll, u.EnrollHash != ""
		}
		return r, nil
	}
	s.drop(in.Step)
	var codes []string
	if p.enroll != "" {
		sealed, err := seal.Seal(s.DataKey, p.enroll)
		if err != nil {
			return Response{}, err
		}
		hashes := make([]string, RecoveryCodes)
		codes = make([]string, RecoveryCodes)
		for i := range codes {
			codes[i] = newRecoveryCode()
			hashes[i] = CodeHash(s.DataKey, u.ID, "recovery", codes[i])
		}
		done, err := s.Store.CompleteSigninEnrollment(ctx, u.ID, sealed, u.EnrollHash, hashes)
		if err != nil {
			return Response{}, err
		}
		if !done { // reset, enrolled or given a new code meanwhile: start over
			return Response{Result: ResultFail, Event: "login_failed"}, nil
		}
		s.notify(ctx, EventEnrolled, u, in, "signin_user.totp_enrolled")
	}
	if recovery {
		s.notify(ctx, EventRecoveryUsed, u, in, "signin_user.recovery_code_used")
	}
	return s.success(ctx, h, u, ipKey, acctKey, p.device, codes)
}

// checkSecond checks the second step: the authenticator code (and while enrolling the
// enrolment code, when one was issued), or a recovery code.
func (s *Service) checkSecond(ctx context.Context, u *store.SigninUser, p *pending, in Request) (ok, recovery bool, err error) {
	if p.enroll != "" {
		if u.TOTPSecret != "" {
			return false, false, nil // enrolled meanwhile
		}
		if u.EnrollHash != "" {
			valid := u.EnrollExpires != nil && s.now().Before(*u.EnrollExpires)
			want := CodeHash(s.DataKey, u.ID, "enroll", in.EnrollCode)
			if !valid || subtle.ConstantTimeCompare([]byte(want), []byte(u.EnrollHash)) != 1 {
				return false, false, nil
			}
		}
	} else if rc := NormalizeCode(in.Recovery); rc != "" {
		if len(rc) > 32 {
			return false, false, nil
		}
		used, err := s.Store.UseSigninRecoveryCode(ctx, u.ID, CodeHash(s.DataKey, u.ID, "recovery", rc))
		return used, used, err
	}
	secret := p.enroll
	if secret == "" {
		if u.TOTPSecret == "" {
			return false, false, nil // two-step was reset meanwhile
		}
		if secret, err = seal.Open(s.DataKey, u.TOTPSecret); err != nil {
			return false, false, err
		}
	}
	step := auth.TOTPStep(secret, strings.TrimSpace(in.Code), s.now())
	if step <= 0 {
		return false, false, nil
	}
	ok, err = s.Store.ClaimSigninTOTPStep(ctx, u.ID, step)
	return ok, false, err
}

// notify records an event administrators hear about (alert and audit log).
func (s *Service) notify(ctx context.Context, kind string, u *store.SigninUser, in Request, action string) {
	host := strings.ToLower(strings.TrimSpace(in.Host))
	s.stats.add(Event{Kind: kind, User: u.Username, Host: host, Client: in.Client, Time: s.now()})
	if err := s.Store.Audit(ctx, nil, action, "signin_user:"+strconv.FormatInt(u.ID, 10),
		map[string]any{"username": u.Username, "host": host}, in.Client); err != nil {
		slog.Warn("sign-in: audit failed", "action", action, "err", err)
	}
}

func (s *Service) success(ctx context.Context, h *store.ProxyHost, u *store.SigninUser, ipKey, acctKey, dev string, recovery []string) (Response, error) {
	s.IP.Refund(ipKey)
	s.Account.Reset(acctKey)
	if err := s.Store.TouchSigninUser(ctx, u.ID); err != nil {
		slog.Warn("sign-in: recording the last sign-in failed", "user", u.ID, "err", err)
	}
	return Response{Result: ResultOK, UserID: u.ID, User: u.Username, Version: u.SessionVersion,
		Hours: h.Login.SessionHours, PassUser: h.Login.PassUser, Event: "login_succeeded",
		Device: s.deviceToken(h.ID, "u:"+u.Username, dev), Recovery: recovery}, nil
}

// logout ends one session: the gateway checked its cookie and sends its id and expiry.
func (s *Service) logout(ctx context.Context, h *store.ProxyHost, in Request) (Response, error) {
	if !validSID(in.SID) || in.Exp <= s.now().Unix() || in.Exp > s.now().Add(time.Duration(validate.MaxSessionHours)*time.Hour).Unix()+60 {
		return Response{Result: ResultFail, Event: "logout"}, nil
	}
	if err := s.Store.RevokeSigninSession(ctx, in.SID, h.ID, time.Unix(in.Exp, 0)); err != nil {
		return Response{}, err
	}
	if s.Revoked != nil {
		s.Revoked()
	}
	return Response{Result: ResultOK, Event: "logout"}, nil
}

// validSID: a session id as the gateway makes them (32 hex characters).
func validSID(v string) bool {
	if len(v) != 32 {
		return false
	}
	for _, c := range v {
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f') {
			return false
		}
	}
	return true
}

// allowed reports whether u is in one of the groups the host's login page lets in.
func allowed(h *store.ProxyHost, u *store.SigninUser) bool {
	for _, g := range h.Login.GroupIDs {
		for _, ug := range u.GroupIDs {
			if g == ug {
				return true
			}
		}
	}
	return false
}

// hostLabel names the site in the authenticator app: the host name the visitor used if it
// belongs to the host, else its first domain.
func hostLabel(name string, h *store.ProxyHost) string {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, d := range h.Domains {
		if d == name {
			return name
		}
	}
	if len(h.Domains) > 0 {
		return h.Domains[0]
	}
	return "corvus"
}

// ------------------------------------------------------------------ pending second steps

func (s *Service) put(p *pending) string {
	tok := auth.RandomToken(24)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.steps == nil {
		s.steps = map[string]*pending{}
	}
	now := s.now()
	if len(s.steps) >= maxSteps {
		for k, v := range s.steps {
			if now.After(v.expires) {
				delete(s.steps, k)
			}
		}
		if len(s.steps) >= maxSteps { // still full: drop an arbitrary one
			for k := range s.steps {
				delete(s.steps, k)
				break
			}
		}
	}
	s.steps[tok] = p
	return tok
}

// takeAttempt atomically reserves one guess against a pending step token,
// preventing concurrent requests from exceeding stepAttempts. It leaves the
// entry in s.steps until finishFailedAttempt sees the limit reached so a valid
// final attempt can still succeed.
func (s *Service) takeAttempt(tok string, hostID int64) *pending {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.steps[tok]
	if p == nil {
		return nil
	}
	if s.now().After(p.expires) || p.attempts >= stepAttempts {
		delete(s.steps, tok)
		return nil
	}
	if p.hostID != hostID {
		return nil
	}
	p.attempts++
	cp := *p
	return &cp
}

func (s *Service) refundAttempt(tok string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.steps[tok]; p != nil && p.attempts > 0 {
		p.attempts--
	}
}

// finishFailedAttempt reports whether the step may be retried after a wrong
// code and drops it once all attempts have been consumed.
func (s *Service) finishFailedAttempt(tok string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.steps[tok]
	if p == nil || p.attempts >= stepAttempts {
		delete(s.steps, tok)
		return false
	}
	return true
}

func (s *Service) drop(tok string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.steps, tok)
}
