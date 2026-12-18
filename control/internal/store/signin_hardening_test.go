package store

import (
	"context"
	"testing"
	"time"
)

// 0041: enrolment codes, recovery codes and signed-out sessions; PINs set before the
// 6-character minimum are reported as short.
func TestSigninHardeningStore(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()

	// a PIN stored before the minimum was recorded
	if l := loginFromJSON(`{"enabled":true,"mode":"pin","pin_hash":"$2a$x","pin_version":1}`); !l.PINShort || !l.PINSet {
		t.Fatalf("legacy pin: %+v", l)
	}
	if l := loginFromJSON(`{"enabled":true,"mode":"pin","pin_hash":"$2a$x","pin_version":2,"pin_min":6}`); l.PINShort {
		t.Fatalf("new pin: %+v", l)
	}
	if l := loginFromJSON(`{"enabled":true,"mode":"users"}`); l.PINShort {
		t.Fatalf("no pin: %+v", l)
	}

	exp := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	u := &SigninUser{Username: "anna", PasswordHash: "x", Enabled: true, TOTPRequired: true, EnrollHash: "e1", EnrollExpires: &exp}
	if err := s.SaveSigninUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	got, _ := s.SigninUserByID(ctx, u.ID)
	if got.EnrollHash != "e1" || got.EnrollExpires == nil || !got.EnrollExpires.Equal(exp) || got.RecoveryLeft != 0 {
		t.Fatalf("stored: %+v", got)
	}
	// enrolment needs the pending code's hash and no secret yet; it uses the code up
	if ok, err := s.CompleteSigninEnrollment(ctx, u.ID, "sealed", "other", []string{"r1"}); ok || err != nil {
		t.Fatalf("wrong code hash: %v %v", ok, err)
	}
	if ok, err := s.CompleteSigninEnrollment(ctx, u.ID, "sealed", "e1", []string{"r1", "r2"}); !ok || err != nil {
		t.Fatalf("enrol: %v %v", ok, err)
	}
	if ok, _ := s.CompleteSigninEnrollment(ctx, u.ID, "sealed2", "", nil); ok {
		t.Fatal("enrolled twice")
	}
	got, _ = s.SigninUserByID(ctx, u.ID)
	if got.TOTPSecret != "sealed" || got.EnrollHash != "" || got.EnrollExpires != nil || got.RecoveryLeft != 2 {
		t.Fatalf("enrolled: %+v", got)
	}
	if ok, _ := s.UseSigninRecoveryCode(ctx, u.ID, "r2"); !ok {
		t.Fatal("recovery code refused")
	}
	if ok, _ := s.UseSigninRecoveryCode(ctx, u.ID, "r2"); ok {
		t.Fatal("recovery code used twice")
	}
	if ok, _ := s.UseSigninRecoveryCode(ctx, 999, "r1"); ok {
		t.Fatal("unknown user")
	}
	got, _ = s.SigninUserByID(ctx, u.ID)
	if got.RecoveryLeft != 1 || got.RecoveryHashes[0] != "r1" {
		t.Fatalf("left: %+v", got)
	}

	// signed-out sessions: listed until they expire
	if err := s.RevokeSigninSession(ctx, "aa", 1, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.RevokeSigninSession(ctx, "aa", 1, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("twice: %v", err)
	}
	if err := s.RevokeSigninSession(ctx, "bb", 1, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListSigninRevoked(ctx)
	if err != nil || len(list) != 1 || list[0] != "aa" {
		t.Fatalf("revoked: %v %v", list, err)
	}
}
