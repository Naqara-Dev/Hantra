package app

import (
	"strings"

	"hantra/internal/apperr"
	"hantra/internal/core"
)

// PortalGuard refuses calls a signed in browser must not make, even with the
// right password. The rule: over the portal you can use and change projects,
// but you cannot change where an existing project's code comes from or where
// its secrets go, read files on this computer, or weaken how the vault and
// servers are protected. Those need the computer itself.
func (b *Bundle) PortalGuard(method string, args []any) error {
	no := apperr.New(apperr.PortalBlocked)
	switch method {
	case "Projects.Create":
		// A folder means a folder on this computer; deploying it would
		// publish whatever is in it.
		in, _ := args[0].(core.ProjectInput)
		if in.SourceType != "git" && in.SourceType != "image" {
			return no
		}
	case "Projects.Update":
		id, _ := args[0].(string)
		up, _ := args[1].(core.ProjectUpdate)
		v, err := b.System.c.Project(id)
		if err != nil {
			return err
		}
		if strings.TrimSpace(up.LocalPath) != "" && up.LocalPath != v.LocalPath {
			return no
		}
		// A new image or server would receive the project's secrets.
		if v.SourceType == "image" && strings.TrimSpace(up.Image) != v.Image {
			return no
		}
		// Picking the first server is fine while there are no secrets yet.
		if v.Target != nil && up.ServerID != "" && up.ServerID != v.Target.ServerID &&
			(v.Target.ServerID != "" || len(v.Target.SecretKeys) > 0) {
			return no
		}
	case "Servers.Create":
		// Keys arrive as uploaded contents, never as a path on this computer.
		in, _ := args[0].(core.ServerInput)
		if strings.TrimSpace(in.KeyPath) != "" {
			return no
		}
	case "Projects.CreateGitKey":
		in, _ := args[0].(core.GitKeyInput)
		if strings.TrimSpace(in.KeyPath) != "" {
			return no
		}
	case "Servers.Update":
		// Pointing a server at another address would send its apps'
		// secrets there on the next deploy.
		id, _ := args[0].(string)
		up, _ := args[1].(core.ServerUpdate)
		s, err := b.System.c.Server(id)
		if err != nil {
			return err
		}
		if strings.TrimSpace(up.Host) != s.Host || up.Port != s.Port || strings.TrimSpace(up.User) != s.User {
			return no
		}
	case "Projects.TrustGitHost":
		// Pinning a first key is fine; replacing a pinned one is not.
		host, _ := args[0].(string)
		key, _ := args[1].(string)
		pinned, _ := b.System.c.DB.GitHostKeys()
		for h, k := range pinned {
			if strings.EqualFold(h, strings.TrimSpace(host)) && k != strings.TrimSpace(key) {
				return no
			}
		}
	case "Vault.Setup":
		if b.System.c.Vault.Status().Initialized {
			return no
		}
	}
	return nil
}
