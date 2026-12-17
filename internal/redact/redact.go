// Package redact masks secret values before text reaches a log file or
// the UI.
package redact

import (
	"sort"
	"strings"
	"sync"
)

const Mask = "••••"

// minLen avoids masking tiny values like "1" or "true" everywhere.
const minLen = 4

type Redactor struct {
	mu      sync.RWMutex
	secrets []string
	r       *strings.Replacer
}

func New(values ...string) *Redactor {
	r := &Redactor{}
	r.Add(values...)
	return r
}

// Add registers secret values. Multi-line values (private keys) are
// also registered line by line, because logs are processed per line.
func (r *Redactor) Add(values ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	seen := map[string]bool{}
	for _, s := range r.secrets {
		seen[s] = true
	}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if len([]rune(s)) < minLen || seen[s] {
			return
		}
		seen[s] = true
		r.secrets = append(r.secrets, s)
	}
	for _, v := range values {
		add(v)
		if strings.Contains(v, "\n") {
			for _, line := range strings.Split(v, "\n") {
				if len(strings.TrimSpace(line)) >= 16 {
					add(line)
				}
			}
		}
	}
	// Longest first so a secret containing another is masked whole.
	sort.Slice(r.secrets, func(i, j int) bool { return len(r.secrets[i]) > len(r.secrets[j]) })
	pairs := make([]string, 0, len(r.secrets)*2)
	for _, s := range r.secrets {
		pairs = append(pairs, s, Mask)
	}
	r.r = strings.NewReplacer(pairs...)
}

func (r *Redactor) String(s string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.r == nil {
		return s
	}
	return r.r.Replace(s)
}
