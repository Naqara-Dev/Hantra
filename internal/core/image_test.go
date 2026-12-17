package core

import (
	"context"
	"strings"
	"testing"

	"hantra/internal/kamal"
)

func TestImageProject(t *testing.T) {
	c := newCore(t)
	ctx := context.Background()
	// Framework and package manager from the UI are ignored for images.
	v, err := c.CreateProject(ctx, ProjectInput{Name: "Automations", SourceType: "image", Image: " n8nio/n8n:1.80.0 ",
		Framework: "nextjs", PackageManager: "pnpm", AppPort: 5678, HealthcheckPath: "/healthz"})
	if err != nil {
		t.Fatal(err)
	}
	if v.Image != "n8nio/n8n:1.80.0" || v.Framework != "image" || v.PackageManager != "" || !v.FolderOK {
		t.Fatalf("got %+v", v.Project)
	}
	files, err := c.PreviewConfig(v.Target.ID)
	if err != nil {
		t.Fatal(err)
	}
	df := files[kamal.PathDockerfile]
	if !strings.Contains(df, "\nFROM n8nio/n8n:1.80.0\n") || strings.Count(df, "FROM ") != 1 || strings.Contains(df, "RUN") {
		t.Fatalf("dockerfile:\n%s", df)
	}
	if !strings.Contains(files[kamal.PathDeploy], "app_port: 5678") {
		t.Fatalf("deploy.yml:\n%s", files[kamal.PathDeploy])
	}

	// Updating checks the new reference; the source type cannot change.
	up := ProjectUpdate{Name: "Automations", AppPort: 5678, HealthcheckPath: "/healthz", Image: "n8nio/n8n:1.81.0", Framework: "rails"}
	if v, err = c.UpdateProject(v.ID, up); err != nil {
		t.Fatal(err)
	}
	if v.Image != "n8nio/n8n:1.81.0" || v.Framework != "image" {
		t.Fatalf("after update %+v", v.Project)
	}
	up.Image = "n8nio/N8N"
	_, err = c.UpdateProject(v.ID, up)
	wantInvalid(t, err, "image", "format")

	// A folder project cannot pick the image template.
	if _, err := c.UpdateProject(v.ID, ProjectUpdate{Name: "x", AppPort: 1, HealthcheckPath: "/", Image: ""}); err == nil {
		t.Fatal("empty image accepted")
	}
}
