package validate

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"hantra/internal/apperr"
)

func reason(err error) string {
	var e *apperr.Error
	if err == nil {
		return ""
	}
	if !apperrAs(err, &e) {
		return "?"
	}
	return e.Params["reason"]
}

func apperrAs(err error, target **apperr.Error) bool {
	e, ok := err.(*apperr.Error)
	if ok {
		*target = e
	}
	return ok
}

type strCase struct {
	in, want, reason string
}

func runStr(t *testing.T, name string, fn func(string, string) (string, error), cases []strCase) {
	t.Helper()
	for _, c := range cases {
		got, err := fn("f", c.in)
		if r := reason(err); r != c.reason {
			t.Errorf("%s(%q): reason %q, want %q (err %v)", name, c.in, r, c.reason, err)
			continue
		}
		if err == nil && got != c.want {
			t.Errorf("%s(%q) = %q, want %q", name, c.in, got, c.want)
		}
		if err != nil {
			if e := err.(*apperr.Error); e.Code != apperr.Invalid || e.Params["field"] != "f" {
				t.Errorf("%s(%q): bad error shape %+v", name, c.in, e)
			}
		}
	}
}

func TestHost(t *testing.T) {
	runStr(t, "Host", Host, []strCase{
		{"203.0.113.10", "203.0.113.10", ""},
		{"  203.0.113.10  ", "203.0.113.10", ""},
		{"VPS.Example.COM.", "vps.example.com", ""},
		{"2001:db8::1", "2001:db8::1", ""},
		{"[2001:db8::1]", "2001:db8::1", ""},
		{"127.0.0.1", "127.0.0.1", ""},
		{"my-server", "my-server", ""},
		{"", "", Required},
		{"   ", "", Required},
		{"ssh://1.2.3.4", "", Scheme},
		{"https://example.com", "", Scheme},
		{"root@1.2.3.4", "", Format},
		{"1.2.3.4/24", "", Format},
		{"1.2.3.4 ", "1.2.3.4", ""},
		{"1.2.3 .4", "", Whitespace},
		{"-oProxyCommand=x", "", Format},
		{"host;rm -rf", "", Whitespace},
		{"host;rm", "", Format},
		{"$(whoami)", "", Format},
		{"`id`", "", Format},
		{"host\nname", "", Control},
		{"host\x00", "", Control},
		{"0.0.0.0", "", Format},
		{"::", "", Format},
		{"224.0.0.1", "", Format},
		{"999.1.1.1", "", Format},
		{"1.2.3", "", Format},
		{"-host.com", "", Format},
		{"host-.com", "", Format},
		{"ho_st.com", "", Format},
		{strings.Repeat("a", 64) + ".com", "", Format},
		{strings.Repeat("a.", 130) + "com", "", Format},
		{"example.com:22", "", Format},
		{"exa mple.com", "", Whitespace},
		{"ünicode.com", "", Format},
	})
}

func TestHostPort(t *testing.T) {
	for _, c := range []struct {
		in   string
		host string
		port int
		r    string
	}{
		{"git.kantor.co.id", "git.kantor.co.id", 0, ""},
		{"git.kantor.co.id:8443", "git.kantor.co.id", 8443, ""},
		{"[2001:db8::1]:2222", "2001:db8::1", 2222, ""},
		{"10.0.0.5:22", "10.0.0.5", 22, ""},
		{"git.kantor.co.id:0", "", 0, Range},
		{"git.kantor.co.id:70000", "", 0, Range},
		{"git.kantor.co.id:abc", "", 0, Format},
		{"https://git.kantor.co.id", "", 0, Scheme},
		{"", "", 0, Required},
	} {
		h, p, err := HostPort("f", c.in)
		if reason(err) != c.r || (err == nil && (h != c.host || p != c.port)) {
			t.Errorf("HostPort(%q) = %q %d %v, want %q %d %q", c.in, h, p, err, c.host, c.port, c.r)
		}
	}
}

func TestPort(t *testing.T) {
	for in, r := range map[string]string{"22": "", "65535": "", "1": "", "0": Range, "65536": Range, "-1": Range, "": Required, "22a": Format, "2 2": Format, "99999999999999999999": Format} {
		if _, err := Port("f", in); reason(err) != r {
			t.Errorf("Port(%q): %v, want %q", in, err, r)
		}
	}
}

func TestUser(t *testing.T) {
	runStr(t, "User", User, []strCase{
		{"root", "root", ""},
		{"deploy", "deploy", ""},
		{"ubuntu_1", "ubuntu_1", ""},
		{"a.b-c", "a.b-c", ""},
		{"", "", Required},
		{"-root", "", Format},
		{"1root", "", Format},
		{"root user", "", Format},
		{"root;id", "", Format},
		{"r@ot", "", Format},
		{strings.Repeat("a", 33), "", Format},
		{"rööt", "", Format},
	})
}

func TestDomain(t *testing.T) {
	runStr(t, "Domain", Domain, []strCase{
		{"", "", ""},
		{"   ", "", ""},
		{"toko.example.id", "toko.example.id", ""},
		{"Toko.Example.ID", "toko.example.id", ""},
		{"https://toko.example.id/", "toko.example.id", ""},
		{"http://toko.example.id", "toko.example.id", ""},
		{"toko.example.id.", "toko.example.id", ""},
		{"xn--80ak6aa92e.com", "xn--80ak6aa92e.com", ""},
		{"a.b.c.example.co.id", "a.b.c.example.co.id", ""},
		{"localhost", "", Format},
		{"example", "", Format},
		{"203.0.113.10", "", Format},
		{"example.com/path", "", Format},
		{"https://example.com/path", "", Format},
		{"example.com:8080", "", Format},
		{"*.example.com", "", Format},
		{"user@example.com", "", Format},
		{"ftp://example.com", "", Scheme},
		{"exa mple.com", "", Whitespace},
		{"tokö.com", "", Format},
		{"example.c", "", Format},
		{"example.123", "", Format},
		{"-bad.com", "", Format},
		{"bad-.com", "", Format},
		{"under_score.com", "", Format},
		{"ex..ample.com", "", Format},
		{"example.com\n", "example.com", ""},
		{"exam\nple.com", "", Control},
	})
}

func TestHealthPath(t *testing.T) {
	runStr(t, "HealthPath", HealthPath, []strCase{
		{"", "/", ""},
		{"/", "/", ""},
		{"up", "/up", ""},
		{"/api/health", "/api/health", ""},
		{"/health?full=1", "", Format},
		{"/a b", "", Format},
		{"//evil", "", Format},
		{"/../etc", "", Format},
		{"/\"quote", "", Format},
		{"/" + strings.Repeat("a", 300), "", TooLong},
		{"/héalth", "", Format},
	})
}

func TestServiceName(t *testing.T) {
	runStr(t, "ServiceName", ServiceName, []strCase{
		{"toko-kopi", "toko-kopi", ""},
		{"app1", "app1", ""},
		{"", "", Required},
		{"Toko", "", Format},
		{"-toko", "", Format},
		{"toko-", "", Format},
		{"toko_kopi", "", Format},
		{"toko kopi", "", Format},
		{"kamal-proxy", "", Reserved},
		{"kamal", "", Reserved},
		{strings.Repeat("a", 64), "", Format},
	})
}

func TestEnvName(t *testing.T) {
	for in, r := range map[string]string{
		"DATABASE_URL": "", "_PRIVATE": "", "a1": "", "NEXT_PUBLIC_X": "",
		"": Required, "1ABC": Format, "A-B": Format, "A B": Format, "A=B": Format, "A.B": Format, "ÄB": Format,
		"HANTRA_SSH_KEY": Reserved, "hantra_x": Reserved, "KAMAL_REGISTRY_PASSWORD": Reserved,
		strings.Repeat("A", 129): TooLong,
	} {
		if err := EnvName("f", in); reason(err) != r {
			t.Errorf("EnvName(%q): %v, want %q", in, err, r)
		}
	}
}

func TestEnvValue(t *testing.T) {
	if err := EnvValue("f", "K", "multi\nline\nvalue"); err != nil {
		t.Error(err)
	}
	if err := EnvValue("f", "K", ""); err != nil {
		t.Error(err)
	}
	if reason(EnvValue("f", "K", "a\x00b")) != Control {
		t.Error("NUL accepted")
	}
	if reason(EnvValue("f", "K", "\xff\xfe")) != Control {
		t.Error("invalid utf8 accepted")
	}
	if reason(EnvValue("f", "K", strings.Repeat("x", MaxEnvValue+1))) != TooLong {
		t.Error("huge value accepted")
	}
}

func TestBranch(t *testing.T) {
	runStr(t, "Branch", Branch, []strCase{
		{"", "", ""},
		{"main", "main", ""},
		{"release/1.2", "release/1.2", ""},
		{"feature/ABC-12_x", "feature/ABC-12_x", ""},
		{"-main", "", Format},
		{"--upload-pack=touch /tmp/x", "", Format},
		{"a..b", "", Format},
		{"a b", "", Format},
		{"a~1", "", Format},
		{"a^", "", Format},
		{"a:b", "", Format},
		{"a?", "", Format},
		{"a*", "", Format},
		{"a[", "", Format},
		{"a\\b", "", Format},
		{"a/", "", Format},
		{"/a", "", Format},
		{"a//b", "", Format},
		{"a.lock", "", Format},
		{"a.", "", Format},
		{".a", "", Format},
		{"a/.b", "", Format},
		{"a@{1}", "", Format},
		{"@", "", Format},
		{"a\nb", "", Format},
		{strings.Repeat("a", 256), "", Format},
	})
}

func TestRepoURL(t *testing.T) {
	for _, c := range []struct {
		in, url, host string
		port          int
		scheme, r     string
	}{
		{"https://github.com/naqara/hantra.git", "https://github.com/naqara/hantra.git", "github.com", 0, "https", ""},
		{"  https://github.com/naqara/hantra  ", "https://github.com/naqara/hantra", "github.com", 0, "https", ""},
		{"HTTPS://GitHub.com/naqara/hantra", "https://github.com/naqara/hantra", "github.com", 0, "https", ""},
		{"https://git.kantor.co.id:8443/tim/app.git", "https://git.kantor.co.id:8443/tim/app.git", "git.kantor.co.id", 8443, "https", ""},
		{"https://dev.azure.com/org/proj/_git/repo", "https://dev.azure.com/org/proj/_git/repo", "dev.azure.com", 0, "https", ""},
		{"https://user@bitbucket.org/team/repo.git", "https://bitbucket.org/team/repo.git", "bitbucket.org", 0, "https", ""},
		{"http://10.0.0.5/tim/app.git", "http://10.0.0.5/tim/app.git", "10.0.0.5", 0, "http", ""},
		{"git@github.com:naqara/hantra.git", "git@github.com:naqara/hantra.git", "github.com", 0, "ssh", ""},
		{"git@GitLab.Kantor.co.id:tim/app.git", "git@gitlab.kantor.co.id:tim/app.git", "gitlab.kantor.co.id", 0, "ssh", ""},
		{"ssh://git@git.kantor.co.id:2222/tim/app.git", "ssh://git@git.kantor.co.id:2222/tim/app.git", "git.kantor.co.id", 2222, "ssh", ""},
		{"ssh://git@[2001:db8::1]:2222/tim/app.git", "ssh://git@[2001:db8::1]:2222/tim/app.git", "2001:db8::1", 2222, "ssh", ""},
		{"", "", "", 0, "", Required},
		{"https://ghp_abcdefghijklmnopqrstuvwxyz@github.com/a/b", "", "", 0, "", Credentials},
		{"https://user:token@github.com/a/b", "", "", 0, "", Credentials},
		{"https://oauth2:glpat-xxxx@gitlab.com/a/b", "", "", 0, "", Credentials},
		{"https://glpat-abc@gitlab.com/a/b", "", "", 0, "", Credentials},
		{"ssh://git:pass@host.com/a/b", "", "", 0, "", Credentials},
		{"file:///etc/passwd", "", "", 0, "", Scheme},
		{"git://github.com/a/b", "", "", 0, "", Scheme},
		{"ext::sh -c touch% /tmp/pwned", "", "", 0, "", Whitespace},
		{"ext::sh", "", "", 0, "", Scheme},
		{"fd::17", "", "", 0, "", Scheme},
		{"-uhttps://github.com/a/b", "", "", 0, "", Scheme},
		{"--upload-pack=touch", "", "", 0, "", Scheme},
		{"/home/me/repo", "", "", 0, "", Format},
		{"../repo", "", "", 0, "", Format},
		{"github.com/a/b", "", "", 0, "", Format},
		{"https://github.com", "", "", 0, "", Format},
		{"https://github.com/", "", "", 0, "", Format},
		{"https://github.com/a/../../b", "", "", 0, "", Format},
		{"https://github.com/a/b?x=1", "", "", 0, "", Format},
		{"https://github.com/a/b#frag", "", "", 0, "", Format},
		{"https://github.com:99999/a/b", "", "", 0, "", Range},
		{"https://-evil.com/a/b", "", "", 0, "", Format},
		{"https://git hub.com/a/b", "", "", 0, "", Whitespace},
		{"https://github.com/a/b\n", "https://github.com/a/b", "github.com", 0, "https", ""},
		{"https://github.com/a\n/b", "", "", 0, "", Control},
		{"git@github.com:-oProxyCommand=x", "", "", 0, "", Format},
		{"git@-oProxy:a/b", "", "", 0, "", Format},
		{"https://" + strings.Repeat("a", 2100) + ".com/a", "", "", 0, "", TooLong},
	} {
		r, err := RepoURL("f", c.in)
		if reason(err) != c.r {
			t.Errorf("RepoURL(%q): reason %q, want %q (%v)", c.in, reason(err), c.r, err)
			continue
		}
		if err == nil && (r.URL != c.url || r.Host != c.host || r.Port != c.port || r.Scheme != c.scheme) {
			t.Errorf("RepoURL(%q) = %+v", c.in, r)
		}
	}
}

func TestToken(t *testing.T) {
	runStr(t, "Token", Token, []strCase{
		{"ghp_abcdefghijklmnop", "ghp_abcdefghijklmnop", ""},
		{"  glpat-abcdefghij \n", "glpat-abcdefghij", ""},
		{"", "", Required},
		{"short", "", TooShort},
		{"has space inside", "", Whitespace},
		{"line\nbreak123", "", Whitespace},
		{strings.Repeat("a", 4097), "", TooLong},
	})
}

func TestPassphraseAndSecret(t *testing.T) {
	for in, r := range map[string]string{"correct horse": "", "12345678": "", "": Required, "short": TooShort, "        ": Format, "abcdefg\x00h": Format, strings.Repeat("a", 1025): TooLong, "kopi☕kopi": ""} {
		if err := Passphrase("f", in); reason(err) != r {
			t.Errorf("Passphrase(%q): %v, want %q", in, err, r)
		}
	}
	if reason(Secret("f", "", 10)) != Required || reason(Secret("f", "12345678901", 10)) != TooLong || Secret("f", " spaced pw ", 64) != nil || reason(Secret("f", "a\x00", 10)) != Control {
		t.Error("Secret checks")
	}
}

func TestText(t *testing.T) {
	runStr(t, "Text", func(f, s string) (string, error) { return Text(f, s, 10) }, []strCase{
		{" Toko Kopi ", "Toko Kopi", ""},
		{"Kopi ☕", "Kopi ☕", ""},
		{"", "", Required},
		{"   ", "", Required},
		{"12345678901", "", TooLong},
		{"a\tb", "", Control},
		{"a\u202eb", "a\u202eb", ""},
		{"a\ufeffb", "", Control},
	})
}

func TestProjectDir(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	os.WriteFile(file, []byte("x"), 0o600)
	home, _ := os.UserHomeDir()
	for _, c := range []struct{ in, r string }{
		{dir, ""},
		{dir + "/", ""},
		{"", Required},
		{"relative/path", Format},
		{filepath.Join(dir, "missing"), NotFound},
		{file, NotDir},
		{rootDir(), TooBroad},
		{home, TooBroad},
		{systemDir(), TooBroad},
		{dir + "\n", ""},
		{"/a\x00b", Control},
	} {
		if _, err := ProjectDir("f", c.in); reason(err) != c.r {
			t.Errorf("ProjectDir(%q): %v, want %q", c.in, err, c.r)
		}
	}
	// a symlink that points at / is still too broad
	link := filepath.Join(dir, "root")
	if os.Symlink("/", link) == nil {
		if _, err := ProjectDir("f", link); reason(err) != TooBroad {
			t.Errorf("symlink to /: %v", err)
		}
	}
}

func TestFile(t *testing.T) {
	dir := t.TempDir()
	small := filepath.Join(dir, "k")
	os.WriteFile(small, []byte("abc"), 0o600)
	big := filepath.Join(dir, "big")
	os.WriteFile(big, make([]byte, 2048), 0o600)
	for _, c := range []struct{ in, r string }{{small, ""}, {big, TooLong}, {dir, Format}, {filepath.Join(dir, "nope"), NotFound}, {"", Required}} {
		if _, err := File("f", c.in, 1024); reason(err) != c.r {
			t.Errorf("File(%q): %v, want %q", c.in, err, c.r)
		}
	}
}

func TestOneOfAndID(t *testing.T) {
	if OneOf("f", "a", "a", "b") != nil || reason(OneOf("f", "c", "a", "b")) != Format || reason(OneOf("f", "", "a")) != Format {
		t.Error("OneOf")
	}
	if ID("f", "0123abcd0123abcd") != nil || reason(ID("f", "")) != Format || reason(ID("f", "../x")) != Format || reason(ID("f", "ABC")) != Format {
		t.Error("ID")
	}
}

// rootDir and systemDir are a filesystem root and a system folder that
// exist on the platform running the test.
func rootDir() string {
	if runtime.GOOS == "windows" {
		return os.Getenv("SystemDrive") + `\`
	}
	return "/"
}

func systemDir() string {
	if runtime.GOOS == "windows" {
		return os.Getenv("SystemRoot")
	}
	return "/etc"
}

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	if got := ExpandHome(" ~/.ssh/id_rsa "); got != filepath.Join(home, ".ssh", "id_rsa") {
		t.Errorf("got %q", got)
	}
	if got := ExpandHome("~other/x"); got != "~other/x" {
		t.Errorf("got %q", got)
	}
	abs := filepath.Join(home, "k")
	if got := ExpandHome(abs); got != abs {
		t.Errorf("got %q", got)
	}
	// "~" alone is the home folder, which is too broad for a project.
	if _, err := ProjectDir("localPath", "~"); err == nil {
		t.Error("home folder accepted as a project")
	}
}
