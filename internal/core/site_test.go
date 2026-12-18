package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbeSite(t *testing.T) {
	cases := []struct {
		name   string
		h      http.HandlerFunc
		shared bool
		want   string
	}{
		{"ok", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }, false, ""},
		{"not found is still the app", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) }, false, ""},
		{"one hop then ok", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/" {
				http.Redirect(w, r, "/home", http.StatusFound)
				return
			}
			w.WriteHeader(200)
		}, false, ""},
		{"elsewhere", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://www.example.com/", http.StatusMovedPermanently)
		}, false, ""},
		{"loop", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/", http.StatusMovedPermanently)
		}, false, "redirectLoop"},
		{"flexible", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cf-Ray", "8f1-SIN")
			w.Header().Set("Server", "cloudflare")
			http.Redirect(w, r, "/", http.StatusMovedPermanently)
		}, false, "cfFlexible"},
		{"flexible behind a web server", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Server", "cloudflare")
			http.Redirect(w, r, "/", http.StatusMovedPermanently)
		}, true, "cfFlexibleShared"},
		{"no certificate", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cf-Ray", "8f1-SIN")
			w.WriteHeader(526)
		}, false, "cfNoCert"},
		{"origin down", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cf-Ray", "8f1-SIN")
			w.WriteHeader(522)
		}, false, "cfOrigin"},
		{"app error", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(502) }, false, "serverError"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(c.h)
			defer srv.Close()
			if got, params := probeSite(context.Background(), srv.URL+"/", c.shared); got != c.want {
				t.Fatalf("got %q (%v), want %q", got, params, c.want)
			}
		})
	}
}

func TestProbeSiteUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	u := srv.URL
	srv.Close()
	if got, params := probeSite(context.Background(), u, false); got != "unreachable" || params["detail"] == "" {
		t.Fatalf("got %q %v", got, params)
	}
}

func TestProbeSiteBadCertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	if got, _ := probeSite(context.Background(), srv.URL, false); got != "certInvalid" {
		t.Fatalf("got %q", got)
	}
}
