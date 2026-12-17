package redact

import (
	"strings"
	"testing"
)

func TestMasksValues(t *testing.T) {
	r := New("s3cr3t-value", "postgres://app:hunter22@db:5432/app")
	in := "connecting to postgres://app:hunter22@db:5432/app with token s3cr3t-value done"
	out := r.String(in)
	if strings.Contains(out, "hunter22") || strings.Contains(out, "s3cr3t-value") {
		t.Fatalf("secret leaked: %q", out)
	}
	if !strings.Contains(out, Mask) {
		t.Fatalf("mask missing: %q", out)
	}
}

func TestShortValuesIgnored(t *testing.T) {
	r := New("1", "on")
	if got := r.String("port 1 on"); got != "port 1 on" {
		t.Fatalf("short values should not be masked: %q", got)
	}
}

func TestMultilineKey(t *testing.T) {
	// Built from parts so secret scanners do not mistake this fake key for a real one.
	pem := "OPENSSH " + "PRIVATE KEY"
	key := "-----BEGIN " + pem + "-----\nb3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQ\nAAAAMwAAAAtzc2gtZWQyNTUxOQAAACDx\n-----END " + pem + "-----"
	r := New(key)
	line := "debug: b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQ"
	if strings.Contains(r.String(line), "b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQ") {
		t.Fatal("key line leaked")
	}
}

func TestOverlappingSecrets(t *testing.T) {
	r := New("abcd", "abcdefgh")
	if got := r.String("x abcdefgh y"); got != "x "+Mask+" y" {
		t.Fatalf("got %q", got)
	}
}

func TestAddLater(t *testing.T) {
	r := New()
	if r.String("token123") != "token123" {
		t.Fatal("empty redactor must pass through")
	}
	r.Add("token123")
	if r.String("token123") != Mask {
		t.Fatal("added secret not masked")
	}
}
