package agify

import (
	"testing"
)

// These tests are offline: they exercise the URI driver's pure string functions,
// which need no network. The client's HTTP behaviour is covered in agify_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "agify" {
		t.Errorf("Scheme = %q, want agify", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != "api.agify.io" {
		t.Errorf("Hosts = %v, want [api.agify.io ...]", info.Hosts)
	}
	if info.Identity.Binary != "agify" {
		t.Errorf("Identity.Binary = %q, want agify", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ in, typ, id string }{
		{"Michael", "name", "Michael"},
		{"alice", "name", "alice"},
		{"https://api.agify.io?name=John", "name", "John"},
		{"agify://name/Bob", "name", "Bob"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("name", "Michael")
	want := "https://api.agify.io?name=Michael"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocate_unknownType(t *testing.T) {
	_, err := Domain{}.Locate("page", "something")
	if err == nil {
		t.Error("expected error for unknown type, got nil")
	}
}
