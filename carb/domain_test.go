package carb

import (
	"testing"
)

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "carb" {
		t.Errorf("Scheme = %q, want carb", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "carb" {
		t.Errorf("Identity.Binary = %q, want carb", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	typ, id, err := Domain{}.Classify("2024-01-15")
	if err != nil {
		t.Fatalf("Classify error: %v", err)
	}
	if typ != "intensity" {
		t.Errorf("type = %q, want intensity", typ)
	}
	if id != "2024-01-15" {
		t.Errorf("id = %q, want 2024-01-15", id)
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("expected error for empty input")
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("intensity", "2024-01-15")
	if err != nil {
		t.Fatalf("Locate error: %v", err)
	}
	want := "https://" + Host + "/intensity/date/2024-01-15"
	if got != want {
		t.Errorf("Locate = %q, want %q", got, want)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "foo")
	if err == nil {
		t.Error("expected error for unknown type")
	}
}
