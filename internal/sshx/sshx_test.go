package sshx

import (
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"hantra/internal/apperr"
)

func TestGenerateAndImport(t *testing.T) {
	kp, err := GenerateKey("hantra@test")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(kp.AuthorizedKey, "ssh-ed25519 ") || !strings.HasSuffix(kp.AuthorizedKey, " hantra@test") {
		t.Fatalf("bad authorized key %q", kp.AuthorizedKey)
	}
	if _, err := Signer(kp.PrivatePEM); err != nil {
		t.Fatal(err)
	}
	again, err := ImportKey([]byte(kp.PrivatePEM), "", "hantra@test")
	if err != nil {
		t.Fatal(err)
	}
	if again.Fingerprint != kp.Fingerprint {
		t.Fatal("fingerprint changed after import")
	}
}

func TestImportEncrypted(t *testing.T) {
	kp, _ := GenerateKey("x")
	s, _ := Signer(kp.PrivatePEM)
	_ = s
	raw, _ := ssh.ParseRawPrivateKey([]byte(kp.PrivatePEM))
	block, err := ssh.MarshalPrivateKeyWithPassphrase(raw, "x", []byte("pw123456"))
	if err != nil {
		t.Fatal(err)
	}
	data := pemEncode(block)
	if _, err := ImportKey(data, "", "x"); !apperr.Is(err, apperr.KeyPassphraseNeeded) {
		t.Fatalf("expected passphrase needed, got %v", err)
	}
	got, err := ImportKey(data, "pw123456", "x")
	if err != nil {
		t.Fatal(err)
	}
	if got.Fingerprint != kp.Fingerprint {
		t.Fatal("fingerprint mismatch")
	}
}

func TestInstallCommandAndValidation(t *testing.T) {
	kp, _ := GenerateKey("hantra@mac")
	if !validKeyLine(kp.AuthorizedKey) {
		t.Fatal("generated key should be valid")
	}
	if validKeyLine("ssh-ed25519 AAAA' ; rm -rf / ; echo '") {
		t.Fatal("quote injection must be rejected")
	}
	if !strings.Contains(InstallCommand(kp.AuthorizedKey), kp.AuthorizedKey) {
		t.Fatal("command missing key")
	}
}

func TestParseProbe(t *testing.T) {
	out := `x86_64
::hantra::
PRETTY_NAME="Ubuntu 24.04.1 LTS"
NAME="Ubuntu"
VERSION_ID="24.04"
::hantra::
Filesystem     1048576-blocks  Used Available Capacity Mounted on
/dev/vda1               48000  9000     39000      19% /
::hantra::
               total        used        free      shared  buff/cache   available
Mem:            1987         512         900           1         600        1300
Swap:              0           0           0
::hantra::
Docker version 27.3.1, build ce12230
::hantra::
0
::hantra::
root docker
::hantra::
kamal-proxy
toko-kopi-web-8c1f2ab
ok
::hantra::
0.0.0.0:22
0.0.0.0:80
[::]:443
127.0.0.1:5432
::hantra::
yes`
	info := ParseProbe(out)
	if !info.ProxyRunning || !info.DockerAccess || !info.Port80 || !info.Port443 || !info.HasCurl {
		t.Fatalf("extended probe %+v", info)
	}
	if info.Arch != "amd64" || info.OS != "Ubuntu 24.04.1 LTS" || info.RAMMB != 1987 ||
		info.DiskFreeMB != 39000 || info.DiskTotalMB != 48000 || info.DockerVersion != "27.3.1" || !info.IsRoot || !info.InDockerGroup {
		t.Fatalf("unexpected %+v", info)
	}
	none := ParseProbe("aarch64\n::hantra::\n::hantra::\n::hantra::\n::hantra::\n::hantra::\n1000\n::hantra::\nubuntu")
	if none.Arch != "arm64" || none.DockerVersion != "" || none.IsRoot || none.ProxyRunning || none.DockerAccess || none.Port80 || none.HasCurl {
		t.Fatalf("unexpected %+v", none)
	}
}

func TestParseListen(t *testing.T) {
	cases := []struct {
		in        string
		p80, p443 bool
	}{
		{"0.0.0.0:22\n127.0.0.1:8080", false, false},
		{"*:80", true, false},
		{"[::]:443\n0.0.0.0:8443", false, true},
		{"0.0.0.0:8080\n:::4430", false, false},
		{"", false, false},
	}
	for _, c := range cases {
		a, b := parseListen(c.in)
		if a != c.p80 || b != c.p443 {
			t.Errorf("%q: got %v %v", c.in, a, b)
		}
	}
}

func TestBannerSoftware(t *testing.T) {
	b := &bannerConn{buf: []byte("SSH-2.0-OpenSSH_9.6p1 Ubuntu-3ubuntu13.5\r\n\x00\x00")}
	if got := b.software(); got != "OpenSSH_9.6p1 Ubuntu-3ubuntu13.5" {
		t.Fatalf("%q", got)
	}
	b = &bannerConn{buf: []byte("hello\nSSH-2.0-dropbear_2022.83\x1b[31m\r\n")}
	if got := b.software(); got != "dropbear_2022.83[31m" {
		t.Fatalf("%q", got)
	}
}
