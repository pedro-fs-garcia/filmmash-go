package auth

import "testing"

func TestIsLocalPath(t *testing.T) {
	cases := map[string]bool{
		"/":                                 true,
		"/ui/history":                       true,
		"/ui/history?tab=votes":             true,
		"/ui/freezeframe/?date=2026-11-27":  true,
		"https://evil.example/":             false,
		"//evil.example":                    false,
		"/\\evil.example":                   false,
		"/\t/evil.example":                  false,
		"/\n/evil.example":                  false,
		"evil.example":                      false,
		"":                                  false,
		"javascript:alert(document.cookie)": false,
	}
	for path, want := range cases {
		if got := isLocalPath(path); got != want {
			t.Errorf("isLocalPath(%q) = %v, want %v", path, got, want)
		}
	}
}
