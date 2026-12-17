package core

import (
	"strings"

	"hantra/internal/vault"
)

// VaultEntry is a vault item with a human label for what owns it.
type VaultEntry struct {
	vault.Item
	Group     string `json:"group"` // server | git | project
	OwnerID   string `json:"ownerId"`
	OwnerName string `json:"ownerName"`
}

func (c *Core) VaultEntries() ([]VaultEntry, error) {
	items, err := c.Vault.List("")
	if err != nil {
		return nil, err
	}
	out := make([]VaultEntry, 0, len(items))
	for _, it := range items {
		e := VaultEntry{Item: it}
		kind, id, _ := strings.Cut(it.Scope, ":")
		switch kind {
		case "server":
			e.Group, e.OwnerID = "server", id
			if s, err := c.DB.Server(id); err == nil {
				e.OwnerName = s.Name
			}
		case "git":
			e.Group, e.OwnerID = "git", id
			if g, err := c.DB.GitCredential(id); err == nil {
				e.OwnerName = g.Name
			}
		case "target":
			e.Group = "project"
			if t, err := c.DB.Target(id); err == nil {
				e.OwnerID = t.ProjectID
				if p, err := c.DB.Project(t.ProjectID); err == nil {
					e.OwnerName = p.Name
				}
			}
		}
		out = append(out, e)
	}
	return out, nil
}
