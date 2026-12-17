package kamal

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Imported holds values read from an existing, hand written deploy.yml.
type Imported struct {
	Service    string            `json:"service"`
	Domain     string            `json:"domain"`
	SSL        bool              `json:"ssl"`
	AppPort    int               `json:"appPort"`
	HealthPath string            `json:"healthPath"`
	EnvClear   map[string]string `json:"envClear"`
	SecretKeys []string          `json:"secretKeys"`
	Dockerfile string            `json:"dockerfile"`
}

type rawDeploy struct {
	Service string `yaml:"service"`
	Proxy   struct {
		SSL         bool   `yaml:"ssl"`
		Host        string `yaml:"host"`
		AppPort     int    `yaml:"app_port"`
		Healthcheck struct {
			Path string `yaml:"path"`
		} `yaml:"healthcheck"`
	} `yaml:"proxy"`
	Builder struct {
		Dockerfile string `yaml:"dockerfile"`
	} `yaml:"builder"`
	Env struct {
		Clear  map[string]any `yaml:"clear"`
		Secret []string       `yaml:"secret"`
	} `yaml:"env"`
}

func Import(dir string) (*Imported, error) {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(PathDeploy)))
	if err != nil {
		return nil, err
	}
	var r rawDeploy
	if err := yaml.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	im := &Imported{Service: r.Service, Domain: r.Proxy.Host, SSL: r.Proxy.SSL, AppPort: r.Proxy.AppPort,
		HealthPath: r.Proxy.Healthcheck.Path, SecretKeys: r.Env.Secret, Dockerfile: r.Builder.Dockerfile, EnvClear: map[string]string{}}
	for k, v := range r.Env.Clear {
		if s, ok := v.(string); ok {
			im.EnvClear[k] = s
		} else if v != nil {
			out, _ := yaml.Marshal(v)
			im.EnvClear[k] = string(out[:len(out)-1])
		}
	}
	return im, nil
}
