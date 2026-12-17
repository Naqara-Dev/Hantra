package core

import (
	"context"
	"regexp"

	"hantra/internal/apperr"
	"hantra/internal/dockerx"
	"hantra/internal/events"
	"hantra/internal/update"
	"hantra/internal/vault"
)

type Settings struct {
	Language   string `json:"language"`
	Theme      string `json:"theme"`
	KamalImage string `json:"kamalImage"`
	DataDir    string `json:"dataDir"`
	Onboarded  bool   `json:"onboarded"`
	// UpdateCheck: look for new versions by itself. On unless turned off.
	UpdateCheck bool `json:"updateCheck"`
}

func (c *Core) Settings() Settings {
	all, _ := c.DB.Settings()
	s := Settings{Language: all["language"], Theme: all["theme"], KamalImage: c.KamalImage(), DataDir: c.DataDir,
		Onboarded: all["onboarded"] == "1", UpdateCheck: all["update_check"] != "0"}
	if s.Theme == "" {
		s.Theme = "system"
	}
	if s.Language == "" {
		s.Language = "en" // English by default; Bahasa Indonesia is one click away
	}
	return s
}

// Only pinned Kamal releases from the official image.
var kamalImageRe = regexp.MustCompile(`^ghcr\.io/basecamp/kamal:v[0-9]+\.[0-9]+\.[0-9]+$`)

func (c *Core) SetSetting(key, value string) error {
	switch key {
	case "language":
		if value != "id" && value != "en" {
			return apperr.New(apperr.Invalid, "field", key)
		}
	case "theme":
		if value != "light" && value != "dark" && value != "system" {
			return apperr.New(apperr.Invalid, "field", key)
		}
	case "kamal_image":
		if !kamalImageRe.MatchString(value) {
			return apperr.New(apperr.Invalid, "field", key, "reason", "format")
		}
	case "update_skip":
		if value != "" && !update.Valid(value) {
			return apperr.New(apperr.Invalid, "field", key, "reason", "format")
		}
	case "onboarded", "mcp_confirm", "update_check":
		if value != "1" && value != "0" {
			return apperr.New(apperr.Invalid, "field", key, "reason", "format")
		}
	case "mcp_level":
		if value != "off" && value != "read" && value != "deploy" {
			return apperr.New(apperr.Invalid, "field", key, "reason", "format")
		}
		if err := c.DB.SetSetting(key, value); err != nil {
			return err
		}
		return c.SyncMCP("")
	default:
		return apperr.New(apperr.Invalid, "field", key)
	}
	return c.DB.SetSetting(key, value)
}

type SystemStatus struct {
	Docker     *dockerx.Status `json:"docker"`
	KamalImage string          `json:"kamalImage"`
	KamalReady bool            `json:"kamalReady"`
	Vault      vault.Status    `json:"vault"`
}

func (c *Core) SystemStatus(ctx context.Context) SystemStatus {
	st, _ := dockerx.Check(ctx)
	img := c.KamalImage()
	ready := st != nil && st.Running && dockerx.ImageExists(ctx, img)
	return SystemStatus{Docker: st, KamalImage: img, KamalReady: ready, Vault: c.Vault.Status()}
}

// PullKamal downloads the pinned Kamal image, streaming progress events.
func (c *Core) PullKamal(ctx context.Context) error {
	if err := dockerx.Require(ctx); err != nil {
		return err
	}
	return dockerx.Pull(ctx, c.KamalImage(), func(p dockerx.PullProgress) {
		c.Events.Emit(events.PullProgress, p)
	})
}
