package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Security exceptions round-trip (SQLite, and PostgreSQL with CORVUS_TEST_PG_URL): hosts,
// times in UTC, origin, enabling; deleting the only host leaves a "hosts" exception
// without hosts (it applies nowhere, see the compiler).
func TestSecurityExceptions(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	h1 := &ProxyHost{Domains: []string{"a.example.com"}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 80, Enabled: true}
	h2 := &ProxyHost{Domains: []string{"b.example.com"}, ForwardScheme: "http", ForwardHost: "app", ForwardPort: 80, Enabled: true}
	for _, h := range []*ProxyHost{h1, h2} {
		if err := s.SaveProxyHost(ctx, h); err != nil {
			t.Fatal(err)
		}
	}
	if next, err := s.NextSecurityExceptionExpiry(ctx, time.Now()); err != nil || next != nil {
		t.Fatalf("no exceptions: next expiry %v %v", next, err)
	}
	seoul := time.FixedZone("KST", 9*3600)
	exp := time.Date(2030, 1, 2, 12, 0, 0, 0, seoul)
	review := time.Date(2029, 6, 1, 0, 0, 0, 0, time.UTC)
	by := int64(7)
	e := &SecurityException{Name: "search", Reason: "search box", Enabled: true, Scope: "hosts", HostIDs: []int64{h1.ID, h2.ID},
		Match: Expression{Groups: [][]Condition{{{Field: "http.path_normalized", Operator: "under", Value: []string{"/search"}}}}},
		Skips: []string{"exploits:sqli"}, ExpiresAt: &exp, ReviewAt: &review, CreatedBy: &by, UpdatedBy: &by}
	if err := s.SaveSecurityException(ctx, e); err != nil {
		t.Fatal(err)
	}
	if e.ID == 0 || len(e.UID) != 20 || string(e.Origin) != `{"kind":"manual"}` {
		t.Fatalf("saved: %+v", e)
	}
	all := &SecurityException{Name: "webhook", Reason: "ci", Enabled: false, Scope: "all", HostIDs: []int64{h1.ID},
		Match: Expression{Groups: [][]Condition{{{Field: "ip.src", Operator: "in", Value: []string{"192.0.2.0/24"}}}}},
		Skips: []string{"waitroom"}, Origin: json.RawMessage(`{"kind":"suggestion","ref":"x"}`)}
	if err := s.SaveSecurityException(ctx, all); err != nil {
		t.Fatal(err)
	}
	got, err := s.SecurityExceptionByID(ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.UID != e.UID || !slices.Equal(got.HostIDs, []int64{h1.ID, h2.ID}) || got.Skips[0] != "exploits:sqli" ||
		got.Match.Groups[0][0].Operator != "under" || got.ExpiresAt == nil || !got.ExpiresAt.Equal(exp) ||
		got.ExpiresAt.Location() != time.UTC || !got.ReviewAt.Equal(review) || *got.CreatedBy != 7 || !got.Enabled {
		t.Fatalf("read back: %+v", got)
	}
	if !got.Expired(exp) || got.Expired(exp.Add(-time.Second)) {
		t.Error("Expired")
	}
	list, err := s.ListSecurityExceptions(ctx)
	if err != nil || len(list) != 2 || list[1].Scope != "all" || len(list[1].HostIDs) != 0 || list[1].Enabled ||
		string(list[1].Origin) != `{"kind":"suggestion","ref":"x"}` || list[1].ExpiresAt != nil || list[1].CreatedBy != nil {
		t.Fatalf("list: %+v %v", list, err)
	}
	// disabled exceptions do not count for the next expiry
	if next, err := s.NextSecurityExceptionExpiry(ctx, time.Now()); err != nil || next == nil || !next.Equal(exp) {
		t.Fatalf("next expiry %v %v", next, err)
	}
	if next, err := s.NextSecurityExceptionExpiry(ctx, exp); err != nil || next != nil {
		t.Fatalf("after the expiry: %v %v", next, err)
	}
	// update: hosts replaced, creator kept
	other := int64(9)
	got.HostIDs, got.Name, got.CreatedBy, got.UpdatedBy, got.ExpiresAt = []int64{h2.ID}, "search 2", nil, &other, nil
	if err := s.SaveSecurityException(ctx, got); err != nil {
		t.Fatal(err)
	}
	got, _ = s.SecurityExceptionByID(ctx, e.ID)
	if got.Name != "search 2" || !slices.Equal(got.HostIDs, []int64{h2.ID}) || *got.CreatedBy != 7 || *got.UpdatedBy != 9 || got.ExpiresAt != nil {
		t.Fatalf("updated: %+v", got)
	}
	if err := s.SetSecurityExceptionEnabled(ctx, e.ID, false, &by); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.SecurityExceptionByID(ctx, e.ID); got.Enabled {
		t.Fatal("still enabled")
	}
	// the only host goes: the exception stays, without hosts
	if err := s.DeleteProxyHost(ctx, h2.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.SecurityExceptionByID(ctx, e.ID); got.Scope != "hosts" || len(got.HostIDs) != 0 {
		t.Fatalf("orphaned: %+v", got)
	}
	// an IP list an exception uses cannot be deleted
	l := &IPList{Name: "partners", Kind: ListKindIP, Items: []string{"192.0.2.0/24"}}
	if err := s.SaveIPList(ctx, l); err != nil {
		t.Fatal(err)
	}
	got.Match.Groups[0] = append(got.Match.Groups[0], Condition{Field: "ip.src", Operator: "in", Value: []string{"list:" + strconv.FormatInt(l.ID, 10)}})
	if err := s.SaveSecurityException(ctx, got); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteIPList(ctx, l.ID); err == nil || !strings.Contains(err.Error(), "security exception") {
		t.Fatalf("list in use deleted: %v", err)
	}
	if err := s.DeleteSecurityException(ctx, e.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteIPList(ctx, l.ID); err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{
		s.DeleteSecurityException(ctx, e.ID),
		s.SetSecurityExceptionEnabled(ctx, e.ID, true, nil),
		s.SaveSecurityException(ctx, &SecurityException{ID: e.ID, Name: "x", Scope: "all"}),
		func() error { _, err := s.SecurityExceptionByID(ctx, e.ID); return err }(),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("missing exception: %v", err)
		}
	}
}
