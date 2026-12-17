package validate

import "testing"

func TestImageRef(t *testing.T) {
	good := []string{
		"nginx", "nginx:1.27.3", "n8nio/n8n:1.80.0", "ghcr.io/org/app:1.2.3", "  ghcr.io/org/app  ",
		"localhost:5000/team/app:dev", "registry.example.com:8443/a/b/c:v1",
		"library/postgres@sha256:" + sha, "ghcr.io/org/app:1.0@sha256:" + sha,
		"my_org/my-app__x:latest", "[::1]:5000/app:1",
	}
	for _, s := range good {
		if _, err := ImageRef("image", s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	bad := map[string]string{
		"":                          Required,
		"   ":                       Required,
		"Nginx":                     Format,
		"Org/app:1":                 Format,
		"ghcr.io/Org/app":           Format,
		"https://ghcr.io/org/app":   Format,
		"ghcr.io/org/app 1.0":       Whitespace,
		"user:pass@ghcr.io/org/app": Format,
		"app@sha256:abc":            Format,
		"app:":                      Format,
		"app:-bad":                  Format,
		"app:.bad":                  Format,
		":tag":                      Format,
		"/app":                      Format,
		"app/":                      Format,
		"a//b":                      Format,
		"-app":                      Format,
		"app-":                      Format,
		"ghcr.io:99999/app":         Format,
		"ghcr.io:0/app":             Format,
		"app;rm -rf /":              Whitespace,
		"app$(id)":                  Format,
		"app\nFROM evil":            Control,
		"app:1\x00":                 Control,
		"app:x/y":                   Format,
	}
	for s, want := range bad {
		_, err := ImageRef("image", s)
		if err == nil {
			t.Errorf("%q: expected %s", s, want)
			continue
		}
		if got := reason(err); got != want {
			t.Errorf("%q: got %s, want %s", s, got, want)
		}
	}
	long := "a"
	for len(long) < 300 {
		long += "/abcdefghij"
	}
	if _, err := ImageRef("image", long); err == nil {
		t.Error("long name accepted")
	}
}

const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
