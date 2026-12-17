package detect

import (
	"path/filepath"
	"testing"
)

func TestFixtures(t *testing.T) {
	cases := []struct {
		dir, framework, pm string
		port               int
		standalone         bool
	}{
		{"nextjs", NextJS, "pnpm", 3000, false},
		{"nextjs-standalone", NextJS, "npm", 3000, true},
		{"vite-spa", Vite, "yarn", StaticPort, false},
		{"express", Node, "npm", 4000, false},
		{"hono-bun", Node, "bun", 3000, false},
		{"static-html", Static, "", StaticPort, false},
		{"unknown", Unknown, "", 3000, false},
		{"with-dockerfile", Dockerfile, "npm", 80, false},
	}
	for _, c := range cases {
		t.Run(c.dir, func(t *testing.T) {
			r, err := Detect(filepath.Join("..", "..", "testdata", "fixtures", c.dir))
			if err != nil {
				t.Fatal(err)
			}
			if r.Framework != c.framework || r.PackageManager != c.pm || r.AppPort != c.port || r.NextStandalone != c.standalone {
				t.Fatalf("got %+v", r)
			}
		})
	}
}

func TestMissingDir(t *testing.T) {
	if _, err := Detect("/definitely/not/here"); err == nil {
		t.Fatal("expected error")
	}
}
