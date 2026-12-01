package validate

import (
	"reflect"
	"strings"
	"testing"

	"corvus/control/internal/store"
)

func validAccessList() store.AccessList {
	return store.AccessList{Name: "office", Users: []store.AccessListUser{{Username: "alice"}}}
}

func TestAccessListValid(t *testing.T) {
	a := validAccessList()
	if err := AccessList(&a); err != nil {
		t.Fatal(err)
	}
}

func TestAccessListNormalizes(t *testing.T) {
	a := validAccessList()
	a.Name = "  office  "
	a.Satisfy = "any"
	a.Allow = []string{"10.0.0.0/8"}
	a.Deny = []string{"192.168.0.0/16"}
	if err := AccessList(&a); err != nil {
		t.Fatal(err)
	}
	if a.Name != "office" {
		t.Errorf("name: got %q", a.Name)
	}
	if a.Satisfy != "all" {
		t.Errorf("satisfy: got %q", a.Satisfy)
	}
	if !reflect.DeepEqual(a.Allow, []string{}) || !reflect.DeepEqual(a.Deny, []string{}) {
		t.Errorf("allow/deny: got %#v / %#v", a.Allow, a.Deny)
	}
}

func TestAccessListNormalizesNilRules(t *testing.T) {
	a := validAccessList()
	if err := AccessList(&a); err != nil {
		t.Fatal(err)
	}
	if a.Allow == nil || a.Deny == nil || len(a.Allow) != 0 || len(a.Deny) != 0 {
		t.Fatalf("allow/deny should be empty non-nil slices, got %#v / %#v", a.Allow, a.Deny)
	}
}

func TestAccessListBoundaries(t *testing.T) {
	ok := map[string]func(a *store.AccessList){
		"name 1 char":       func(a *store.AccessList) { a.Name = "a" },
		"name 64 chars":     func(a *store.AccessList) { a.Name = strings.Repeat("a", 64) },
		"name symbols":      func(a *store.AccessList) { a.Name = "9 a_b.c-d" },
		"name starts digit": func(a *store.AccessList) { a.Name = "1office" },
		"username symbols":  func(a *store.AccessList) { a.Users[0].Username = "a.b_c@d-e" },
		"username 1 char":   func(a *store.AccessList) { a.Users[0].Username = "a" },
		"username 64 chars": func(a *store.AccessList) { a.Users[0].Username = strings.Repeat("a", 64) },
		"username uppercase and digits": func(a *store.AccessList) {
			a.Users[0].Username = "User01"
		},
		"two users": func(a *store.AccessList) {
			a.Users = append(a.Users, store.AccessListUser{Username: "bob"})
		},
		"usernames differ only by case": func(a *store.AccessList) {
			a.Users = append(a.Users, store.AccessListUser{Username: "Alice"})
		},
	}
	for name, mut := range ok {
		a := validAccessList()
		mut(&a)
		if err := AccessList(&a); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAccessListRejects(t *testing.T) {
	bad := []struct {
		name  string
		field string
		code  string
		mut   func(a *store.AccessList)
	}{
		{"empty name", "name", "invalid", func(a *store.AccessList) { a.Name = "" }},
		{"spaces-only name", "name", "invalid", func(a *store.AccessList) { a.Name = "   " }},
		{"name 65 chars", "name", "invalid", func(a *store.AccessList) { a.Name = strings.Repeat("a", 65) }},
		{"name starts with dash", "name", "invalid", func(a *store.AccessList) { a.Name = "-office" }},
		{"name starts with underscore", "name", "invalid", func(a *store.AccessList) { a.Name = "_office" }},
		{"name with slash", "name", "invalid", func(a *store.AccessList) { a.Name = "office/main" }},
		{"empty username", "users", "invalid", func(a *store.AccessList) { a.Users[0].Username = "" }},
		{"username with space", "users", "invalid", func(a *store.AccessList) { a.Users[0].Username = "bad name" }},
		{"non-ASCII username", "users", "invalid", func(a *store.AccessList) { a.Users[0].Username = "ü" }},
		{"username 65 chars", "users", "invalid", func(a *store.AccessList) { a.Users[0].Username = strings.Repeat("a", 65) }},
		{"username with colon", "users", "invalid", func(a *store.AccessList) { a.Users[0].Username = "a:b" }},
		{"duplicate username", "users", "duplicate", func(a *store.AccessList) {
			a.Users = append(a.Users, store.AccessListUser{Username: "alice"})
		}},
		{"no users", "users", "empty", func(a *store.AccessList) { a.Users = nil }},
		{"empty users slice", "users", "empty", func(a *store.AccessList) { a.Users = []store.AccessListUser{} }},
	}
	for _, c := range bad {
		a := validAccessList()
		c.mut(&a)
		err := AccessList(&a)
		errs, ok := err.(Errors)
		if !ok || len(errs) != 1 {
			t.Errorf("%s: expected exactly one error, got %v", c.name, err)
			continue
		}
		if got := fieldCodes(err); got[c.field] != c.code {
			t.Errorf("%s: expected %s/%s, got %v", c.name, c.field, c.code, got)
		}
	}
}

func TestAccessListNormalizesEvenWhenInvalid(t *testing.T) {
	a := store.AccessList{Name: "  ", Satisfy: "any", Allow: []string{"10.0.0.0/8"}, Deny: []string{"all"}}
	if err := AccessList(&a); err == nil {
		t.Fatal("expected an error")
	}
	if a.Name != "" {
		t.Errorf("name: got %q, want empty", a.Name)
	}
	if a.Satisfy != "all" || a.Allow == nil || a.Deny == nil || len(a.Allow) != 0 || len(a.Deny) != 0 {
		t.Fatalf("got satisfy %q, allow %#v, deny %#v", a.Satisfy, a.Allow, a.Deny)
	}
}

func TestAccessListReportsEveryProblem(t *testing.T) {
	a := store.AccessList{Name: "-bad", Users: []store.AccessListUser{{Username: "bad name"}, {Username: "bad name"}}}
	errs, ok := AccessList(&a).(Errors)
	if !ok {
		t.Fatalf("expected Errors, got %T", AccessList(&a))
	}
	got := map[string]int{}
	for _, e := range errs {
		got[e.Field+"/"+e.Code]++
	}
	want := map[string]int{"name/invalid": 1, "users/invalid": 2, "users/duplicate": 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAccessListEmptyUsernameDuplicate(t *testing.T) {
	a := validAccessList()
	a.Users = []store.AccessListUser{{Username: ""}, {Username: ""}}
	errs, ok := AccessList(&a).(Errors)
	if !ok {
		t.Fatalf("expected Errors, got %T", AccessList(&a))
	}
	got := map[string]int{}
	for _, e := range errs {
		got[e.Field+"/"+e.Code]++
	}
	want := map[string]int{"users/invalid": 2, "users/duplicate": 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestClientIPMode(t *testing.T) {
	for _, m := range []string{"direct", "cloudflare", "trusted_proxies"} {
		if !ClientIPMode(m) {
			t.Errorf("%q: rejected", m)
		}
	}
	for _, m := range []string{"", "Direct", "trusted-proxies", "cloudflare ", " direct", "proxy", "CLOUDFLARE"} {
		if ClientIPMode(m) {
			t.Errorf("%q: accepted", m)
		}
	}
}
