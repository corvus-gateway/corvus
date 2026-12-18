package signin

import (
	"strings"
	"sync"
	"testing"
	"time"

	"corvus/control/internal/auth"
	"corvus/control/internal/store"
)

// A shared PIN guessed from many addresses: the login page's own failure budget stops
// it, whatever the client; a browser that signed in before still gets in.
func TestHostBudgetAcrossClients(t *testing.T) {
	e := newEnv(t)
	e.svc.Host = NewBudget(5, 10*time.Minute)
	pin, _ := auth.HashSecret("471108")
	h := e.host(store.HostLogin{Enabled: true, Mode: store.LoginPIN, PINHash: pin, PINVersion: 2, SessionHours: 24})

	ok := e.sign(Request{HostID: h.ID, Secret: "471108", Client: "192.0.2.200"})
	if ok.Result != ResultOK || ok.Device == "" {
		t.Fatalf("first sign-in: %+v", ok)
	}
	for i := range 5 {
		if r := e.sign(Request{HostID: h.ID, Secret: "000000", Client: "198.51.100." + itoa(i)}); r.Result != ResultFail {
			t.Fatalf("guess %d: %+v", i, r)
		}
	}
	// a new client with the right PIN: the page is locked for unknown browsers
	r := e.sign(Request{HostID: h.ID, Secret: "471108", Client: "203.0.113.77"})
	if r.Result != ResultLimited || r.RetryAfter < 30 {
		t.Fatalf("budget not enforced: %+v", r)
	}
	// the known browser still signs in, and its token is renewed (same device)
	r = e.sign(Request{HostID: h.ID, Secret: "471108", Client: "203.0.113.78", Device: ok.Device})
	if r.Result != ResultOK || r.Device == "" || strings.Split(r.Device, ".")[0] != strings.Split(ok.Device, ".")[0] {
		t.Fatalf("known device: %+v", r)
	}
	// a token of another host, or of the PIN before it changed, is no known device
	h.Login.PINVersion = 3
	_ = e.st.SaveProxyHost(e.ctx, h)
	if r := e.sign(Request{HostID: h.ID, Secret: "471108", Client: "203.0.113.79", Device: ok.Device}); r.Result != ResultLimited {
		t.Fatalf("old PIN's device token: %+v", r)
	}
	if got := e.svc.Failures(10*time.Minute, e.now); got["photos.example.com"] < 6 {
		t.Fatalf("failure statistics: %v", got)
	}
}

// Every lock-out in a row lasts twice as long, up to the cap; a quiet hour resets it.
func TestBudgetBackoff(t *testing.T) {
	b := &Budget{Max: 2, Window: time.Minute, Base: time.Minute, Cap: 4 * time.Minute, Reset: time.Hour}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	lock := func() time.Duration {
		t.Helper()
		for range 2 {
			if ok, _ := b.Allow(7, now); !ok {
				t.Fatal("refused within the budget")
			}
		}
		ok, d := b.Allow(7, now)
		if ok {
			t.Fatal("budget not enforced")
		}
		if ok2, d2 := b.Allow(7, now.Add(d-time.Second)); ok2 || d2 != time.Second {
			t.Fatalf("lock: %v %v", ok2, d2)
		}
		now = now.Add(d)
		return d
	}
	for i, want := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 4 * time.Minute} {
		if d := lock(); d != want {
			t.Fatalf("lock-out %d: %v, want %v", i, d, want)
		}
	}
	now = now.Add(2 * time.Hour)
	if d := lock(); d != time.Minute {
		t.Fatalf("after a quiet time: %v", d)
	}
	// a right answer gives the attempt back
	b.Allow(8, now)
	b.Refund(8)
	b.Allow(8, now)
	if ok, _ := b.Allow(8, now); !ok {
		t.Fatal("refund ignored")
	}
}

// Parallel guesses from one client get no more checks than the limit allows (the
// limit is checked and counted in one step).
func TestClientLimitParallel(t *testing.T) {
	e := newEnv(t)
	e.svc.MaxHashing = 64
	pin, _ := auth.HashSecret("471108")
	h := e.host(store.HostLogin{Enabled: true, Mode: store.LoginPIN, PINHash: pin, PINVersion: 1, SessionHours: 24})
	var mu sync.Mutex
	results := map[string]int{}
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			r, err := e.svc.SignIn(e.ctx, Request{HostID: h.ID, Secret: "000000", Client: "198.51.100.1"})
			if err != nil {
				t.Error(err)
			}
			mu.Lock()
			results[r.Result]++
			mu.Unlock()
		})
	}
	wg.Wait()
	if results[ResultFail] != 5 || results[ResultLimited] != 35 {
		t.Fatalf("parallel attempts: %v (limit 5)", results)
	}
}

// Failures from elsewhere lock a user name, but not for a browser the user signed in
// with before (it counts its own failures).
func TestAccountLockKnownDevice(t *testing.T) {
	e := newEnv(t)
	fam := e.group("family")
	h := e.host(store.HostLogin{Enabled: true, Mode: store.LoginUsers, GroupIDs: []int64{fam}, SessionHours: 168})
	e.user("anna", "correct horse", false, fam)
	e.user("bob", "bobs password", false, fam)

	first := e.sign(Request{HostID: h.ID, Username: "anna", Secret: "correct horse", Client: "192.0.2.1"})
	if first.Result != ResultOK || first.Device == "" {
		t.Fatalf("first sign-in: %+v", first)
	}
	for i := range 3 {
		e.sign(Request{HostID: h.ID, Username: "anna", Secret: "guess", Client: "198.51.100." + itoa(i)})
	}
	if r := e.sign(Request{HostID: h.ID, Username: "anna", Secret: "correct horse", Client: "192.0.2.2"}); r.Result != ResultLimited {
		t.Fatalf("account lock: %+v", r)
	}
	if r := e.sign(Request{HostID: h.ID, Username: "anna", Secret: "correct horse", Client: "192.0.2.2", Device: first.Device}); r.Result != ResultOK {
		t.Fatalf("known device locked out: %+v", r)
	}
	// the token is bound to the user name
	if r := e.sign(Request{HostID: h.ID, Username: "bob", Secret: "bobs password", Client: "192.0.2.3", Device: first.Device}); r.Result != ResultOK {
		t.Fatalf("bob: %+v", r)
	}
	for i := range 3 {
		e.sign(Request{HostID: h.ID, Username: "bob", Secret: "guess", Client: "198.51.100.1" + itoa(i)})
	}
	if r := e.sign(Request{HostID: h.ID, Username: "bob", Secret: "bobs password", Client: "192.0.2.4", Device: first.Device}); r.Result != ResultLimited {
		t.Fatalf("anna's device token unlocked bob: %+v", r)
	}
	// a forged or expired token is none
	if r := e.sign(Request{HostID: h.ID, Username: "bob", Secret: "bobs password", Client: "192.0.2.5", Device: first.Device + "x"}); r.Result != ResultLimited {
		t.Fatalf("forged token: %+v", r)
	}
}

// Password checks wait for a free slot; when none frees up in time, the attempt is
// answered "limited" without checking (and without counting it).
func TestHashingBound(t *testing.T) {
	old := hashWait
	hashWait = 50 * time.Millisecond
	t.Cleanup(func() { hashWait = old })
	e := newEnv(t)
	e.svc.MaxHashing = 1
	pin, _ := auth.HashSecret("471108")
	h := e.host(store.HostLogin{Enabled: true, Mode: store.LoginPIN, PINHash: pin, PINVersion: 1, SessionHours: 24})
	e.sign(Request{HostID: h.ID, Secret: "471108"}) // creates the slots
	e.svc.hashing <- struct{}{}                     // all taken
	for range 6 {
		if r := e.sign(Request{HostID: h.ID, Secret: "471108"}); r.Result != ResultLimited || r.RetryAfter != 5 {
			t.Fatalf("busy: %+v", r)
		}
	}
	<-e.svc.hashing
	if r := e.sign(Request{HostID: h.ID, Secret: "471108"}); r.Result != ResultOK {
		t.Fatalf("busy attempts were counted: %+v", r)
	}
}

// Enrolment needs the code an administrator issued (when one was issued); the first
// sign-in gets recovery codes, and administrators are told.
func TestEnrollCodeAndRecovery(t *testing.T) {
	e := newEnv(t)
	fam := e.group("family")
	h := e.host(store.HostLogin{Enabled: true, Mode: store.LoginUsers, GroupIDs: []int64{fam}, SessionHours: 168})
	u := e.user("anna", "correct horse", true, fam)
	enroll := NewEnrollCode()
	exp := e.now.Add(EnrollCodeTTL)
	u.EnrollHash, u.EnrollExpires = CodeHash(e.svc.DataKey, u.ID, "enroll", enroll), &exp
	if err := e.st.SaveSigninUser(e.ctx, u); err != nil {
		t.Fatal(err)
	}

	r := e.sign(Request{HostID: h.ID, Host: "photos.example.com", Username: "anna", Secret: "correct horse"})
	if r.Result != ResultEnroll || !r.EnrollCode {
		t.Fatalf("enroll: %+v", r)
	}
	secret, step := r.KeyText, r.Step
	// the password alone (with a valid authenticator code) does not enrol
	for _, c := range []string{"", "AAAA-BBBB-CCCC"} {
		if r := e.sign(Request{HostID: h.ID, Step: step, Code: code(secret, e.now), EnrollCode: c}); r.Result != ResultEnroll || !r.EnrollCode {
			t.Fatalf("enrolled with enrolment code %q: %+v", c, r)
		}
	}
	if got, _ := e.st.SigninUserByID(e.ctx, u.ID); got.TOTPEnrolled {
		t.Fatal("secret stored")
	}
	r = e.sign(Request{HostID: h.ID, Host: "photos.example.com", Step: step, Code: code(secret, e.now), EnrollCode: strings.ToLower(enroll)})
	if r.Result != ResultOK || len(r.Recovery) != RecoveryCodes {
		t.Fatalf("enrolled: %+v", r)
	}
	recovery := r.Recovery
	got, _ := e.st.SigninUserByID(e.ctx, u.ID)
	if !got.TOTPEnrolled || got.EnrollHash != "" || got.EnrollExpires != nil || got.RecoveryLeft != RecoveryCodes {
		t.Fatalf("stored: %+v", got)
	}
	ev := e.svc.DrainEvents()
	if len(ev) != 1 || ev[0].Kind != EventEnrolled || ev[0].User != "anna" || ev[0].Host != "photos.example.com" {
		t.Fatalf("events: %+v", ev)
	}
	if list, _ := e.st.ListAudit(e.ctx, 1); len(list) != 1 || list[0].Action != "signin_user.totp_enrolled" {
		t.Fatalf("audit: %+v", list)
	}

	// a recovery code signs in once instead of the authenticator code
	e.now = e.now.Add(time.Minute)
	r = e.sign(Request{HostID: h.ID, Username: "anna", Secret: "correct horse"})
	if r.Result != ResultTOTP {
		t.Fatalf("totp: %+v", r)
	}
	if r := e.sign(Request{HostID: h.ID, Step: r.Step, Recovery: " " + strings.ToLower(recovery[3]) + " "}); r.Result != ResultOK {
		t.Fatalf("recovery code: %+v", r)
	}
	if ev := e.svc.DrainEvents(); len(ev) != 1 || ev[0].Kind != EventRecoveryUsed {
		t.Fatalf("events: %+v", ev)
	}
	r = e.sign(Request{HostID: h.ID, Username: "anna", Secret: "correct horse"})
	if r := e.sign(Request{HostID: h.ID, Step: r.Step, Recovery: recovery[3]}); r.Result != ResultTOTP {
		t.Fatalf("recovery code reused: %+v", r)
	}
	if got, _ := e.st.SigninUserByID(e.ctx, u.ID); got.RecoveryLeft != RecoveryCodes-1 {
		t.Fatalf("left: %d", got.RecoveryLeft)
	}

	// an expired enrolment code no longer enrols
	bob := e.user("bob", "bobs password", true, fam)
	c2 := NewEnrollCode()
	past := e.now.Add(-time.Second)
	bob.EnrollHash, bob.EnrollExpires = CodeHash(e.svc.DataKey, bob.ID, "enroll", c2), &past
	_ = e.st.SaveSigninUser(e.ctx, bob)
	r = e.sign(Request{HostID: h.ID, Username: "bob", Secret: "bobs password", Client: "192.0.2.9"})
	if r := e.sign(Request{HostID: h.ID, Step: r.Step, Code: code(r.KeyText, e.now), EnrollCode: c2, Client: "192.0.2.9"}); r.Result == ResultOK {
		t.Fatalf("expired enrolment code: %+v", r)
	}
	// anna's code does not work for bob
	future := e.now.Add(time.Hour)
	bob.EnrollExpires = &future
	_ = e.st.SaveSigninUser(e.ctx, bob)
	r = e.sign(Request{HostID: h.ID, Username: "bob", Secret: "bobs password", Client: "192.0.2.10"})
	if r := e.sign(Request{HostID: h.ID, Step: r.Step, Code: code(r.KeyText, e.now), EnrollCode: enroll, Client: "192.0.2.10"}); r.Result == ResultOK {
		t.Fatalf("another user's code: %+v", r)
	}

	// a user waiting since before enrolment codes existed (none issued) still enrols
	carl := e.user("carl", "carls password", true, fam)
	r = e.sign(Request{HostID: h.ID, Username: "carl", Secret: "carls password", Client: "192.0.2.11"})
	if r.Result != ResultEnroll || r.EnrollCode {
		t.Fatalf("legacy enrol: %+v", r)
	}
	if r := e.sign(Request{HostID: h.ID, Step: r.Step, Code: code(r.KeyText, e.now), Client: "192.0.2.11"}); r.Result != ResultOK {
		t.Fatalf("legacy enrolled: %+v", r)
	}
	_ = carl
}

// Signing out ends the one session: its id is kept (until it would have expired) and
// pushed to the gateway.
func TestLogoutRevokes(t *testing.T) {
	e := newEnv(t)
	pin, _ := auth.HashSecret("471108")
	h := e.host(store.HostLogin{Enabled: true, Mode: store.LoginPIN, PINHash: pin, PINVersion: 1, SessionHours: 24})
	e.svc.Now = nil // the store prunes by the real clock
	pushed := 0
	e.svc.Revoked = func() { pushed++ }
	sid := strings.Repeat("ab", 16)
	exp := time.Now().Add(time.Hour).Unix()
	if r := e.sign(Request{HostID: h.ID, Op: "logout", SID: sid, Exp: exp}); r.Result != ResultOK || pushed != 1 {
		t.Fatalf("logout: %+v %d", r, pushed)
	}
	for name, in := range map[string]Request{
		"bad sid":   {SID: "../etc", Exp: exp},
		"expired":   {SID: strings.Repeat("cd", 16), Exp: time.Now().Unix() - 1},
		"too long":  {SID: strings.Repeat("ef", 16), Exp: time.Now().Add(800 * time.Hour).Unix()},
		"uppercase": {SID: strings.Repeat("AB", 16), Exp: exp},
	} {
		in.HostID, in.Op = h.ID, "logout"
		if r := e.sign(in); r.Result != ResultFail {
			t.Fatalf("%s: %+v", name, r)
		}
	}
	list, err := e.st.ListSigninRevoked(e.ctx)
	if err != nil || len(list) != 1 || list[0] != sid {
		t.Fatalf("revoked: %v %v", list, err)
	}
	st, err := (&Sessions{Store: e.st}).State(e.ctx)
	if err != nil || len(st.Revoked) != 1 || st.Revoked[0] != sid {
		t.Fatalf("pushed state: %+v %v", st, err)
	}
}
