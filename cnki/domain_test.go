package cnki

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "cnki" {
		t.Errorf("Scheme = %q, want cnki", info.Scheme)
	}
	if len(info.Hosts) == 0 {
		t.Error("Hosts is empty")
	}
	if info.Identity.Binary != "cnki" {
		t.Errorf("Identity.Binary = %q, want cnki", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		in      string
		wantTyp string
		wantID  string
		wantErr bool
	}{
		{"DXLW202401001", "paper", "DXLW202401001", false},
		{"JSJX202401001", "paper", "JSJX202401001", false},
		{"https://kns.cnki.net/kns8s/detail/detail.aspx?filename=CJFD2024001&dbcode=CJFD", "paper", "CJFD2024001", false},
		{"", "", "", true},
		{"ab", "", "", true}, // too short
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("Classify(%q): want error, got nil", tc.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("Classify(%q): unexpected error %v", tc.in, err)
			continue
		}
		if typ != tc.wantTyp || id != tc.wantID {
			t.Errorf("Classify(%q) = (%q, %q), want (%q, %q)",
				tc.in, typ, id, tc.wantTyp, tc.wantID)
		}
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("paper", "DXLW202401001")
	if err != nil {
		t.Fatal(err)
	}
	want := BaseURL + "/kns8s/detail/detail.aspx?filename=DXLW202401001"
	if got != want {
		t.Errorf("Locate = %q, want %q", got, want)
	}

	_, err = Domain{}.Locate("unknown", "123")
	if err == nil {
		t.Error("expected error for unknown type")
	}
}

func TestDomainRegistered(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := h.Domain("cnki"); !ok {
		t.Fatal("cnki domain not registered")
	}
}
