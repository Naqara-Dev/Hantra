package kamal

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Imported holds values read from an existing, hand written deploy.yml
// and .kamal/secrets. Secret values stay on the Go side: only the names,
// and whether a value was found, reach the UI.
type Imported struct {
	Service    string            `json:"service"`
	Domain     string            `json:"domain"`
	SSL        bool              `json:"ssl"`
	AppPort    int               `json:"appPort"`
	HealthPath string            `json:"healthPath"`
	EnvClear   map[string]string `json:"envClear"`
	SecretKeys []string          `json:"secretKeys"`
	// Found lists the secrets whose value could be read safely.
	Found      []string `json:"found"`
	Hosts      []string `json:"hosts"`
	Dockerfile string   `json:"dockerfile"`

	values map[string]string
}

// SecretValue returns a secret value found while importing.
func (im *Imported) SecretValue(key string) (string, bool) {
	v, ok := im.values[key]
	return v, ok
}

type rawDeploy struct {
	Service string    `yaml:"service"`
	Servers yaml.Node `yaml:"servers"`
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
		HealthPath: r.Proxy.Healthcheck.Path, Dockerfile: r.Builder.Dockerfile, EnvClear: map[string]string{},
		SecretKeys: []string{}, Found: []string{}, Hosts: hosts(&r.Servers), values: map[string]string{}}
	for k, v := range r.Env.Clear {
		if s, ok := v.(string); ok {
			im.EnvClear[k] = s
		} else if v != nil {
			out, _ := yaml.Marshal(v)
			im.EnvClear[k] = string(out[:len(out)-1])
		}
	}
	secrets := ReadSecrets(dir)
	for _, s := range r.Env.Secret {
		// "DB_PASSWORD:MAIN_DB_PASSWORD" sets DB_PASSWORD from the secret
		// MAIN_DB_PASSWORD.
		key, from, _ := strings.Cut(strings.TrimSpace(s), ":")
		if from == "" {
			from = key
		}
		if key == "" {
			continue
		}
		im.SecretKeys = append(im.SecretKeys, key)
		if v, ok := secrets[from]; ok {
			im.values[key] = v
			im.Found = append(im.Found, key)
		}
	}
	return im, nil
}

// hosts collects server addresses from the forms Kamal accepts:
// a list, roles with lists, or roles with a hosts list.
func hosts(n *yaml.Node) []string {
	out := []string{}
	seen := map[string]bool{}
	var walk func(n *yaml.Node, depth int)
	walk = func(n *yaml.Node, depth int) {
		if depth > 4 {
			return
		}
		switch n.Kind {
		case yaml.ScalarNode:
			h := strings.TrimSpace(n.Value)
			if h != "" && !seen[h] {
				seen[h] = true
				out = append(out, h)
			}
		case yaml.SequenceNode:
			for _, c := range n.Content {
				if c.Kind == yaml.MappingNode && len(c.Content) >= 2 {
					// "- 1.2.3.4: [tag]" names a host with tags.
					walk(c.Content[0], depth+1)
					continue
				}
				walk(c, depth+1)
			}
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				k, v := n.Content[i].Value, n.Content[i+1]
				switch k {
				case "hosts":
					walk(v, depth+1)
				case "cmd", "options", "labels", "env", "tags", "proxy", "logging":
				default:
					if v.Kind != yaml.ScalarNode {
						walk(v, depth+1) // a role
					}
				}
			}
		}
	}
	walk(n, 0)
	return out
}

var (
	refRe = regexp.MustCompile(`^\$\{?([A-Za-z_][A-Za-z0-9_]*)\}?$`)
	catRe = regexp.MustCompile(`^\$\(\s*cat\s+([A-Za-z0-9_./-]+)\s*\)$`)
)

// ReadSecrets reads .kamal/secrets-common and .kamal/secrets and returns
// the values Hantra can work out without running anything:
//
//   - a plain value,
//   - $NAME, looked up in the project's .env files,
//   - $(cat path), a file inside the project folder.
//
// Anything else, such as a password manager command, is left out and the
// user fills it in. Values never come from Hantra's own environment, so a
// cloned repository cannot pull the user's shell secrets into its app.
func ReadSecrets(dir string) map[string]string {
	out := map[string]string{}
	var dotenv map[string]string
	for _, name := range []string{".kamal/secrets-common", ".kamal/secrets"} {
		b, err := readSmall(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(bytes.NewReader(b))
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			line = strings.TrimPrefix(line, "export ")
			k, raw, ok := strings.Cut(line, "=")
			k = strings.TrimSpace(k)
			if !ok || k == "" {
				continue
			}
			raw = strings.TrimSpace(raw)
			single := len(raw) >= 2 && raw[0] == '\'' && raw[len(raw)-1] == '\''
			if single || (len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"') {
				raw = raw[1 : len(raw)-1]
			}
			switch {
			case single || !strings.Contains(raw, "$"):
				if raw != "" {
					out[k] = raw
				}
			case refRe.MatchString(raw):
				if dotenv == nil {
					dotenv = readDotenvs(dir)
				}
				if v := dotenv[refRe.FindStringSubmatch(raw)[1]]; v != "" {
					out[k] = v
				}
			case catRe.MatchString(raw):
				if v, ok := readInside(dir, catRe.FindStringSubmatch(raw)[1]); ok {
					out[k] = v
				}
			}
		}
	}
	return out
}

// readInside reads a small file that must stay inside dir.
func readInside(dir, rel string) (string, bool) {
	if filepath.IsAbs(rel) || strings.Contains(rel, "..") {
		return "", false
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", false
	}
	p, err := filepath.EvalSymlinks(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		return "", false
	}
	if r, err := filepath.Rel(root, p); err != nil || strings.HasPrefix(r, "..") {
		return "", false
	}
	b, err := readSmall(p)
	if err != nil {
		return "", false
	}
	v := strings.TrimRight(string(b), "\r\n")
	return v, v != ""
}

// readDotenvs reads simple KEY=value pairs from the project's .env files;
// .env.production wins over .env.
func readDotenvs(dir string) map[string]string {
	out := map[string]string{}
	for _, name := range []string{".env", ".env.production"} {
		b, err := readSmall(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(bytes.NewReader(b))
		for sc.Scan() {
			line := strings.TrimPrefix(strings.TrimSpace(sc.Text()), "export ")
			k, v, ok := strings.Cut(line, "=")
			if !ok || strings.HasPrefix(k, "#") {
				continue
			}
			v = strings.TrimSpace(v)
			if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
				v = v[1 : len(v)-1]
			}
			out[strings.TrimSpace(k)] = v
		}
	}
	return out
}

func readSmall(p string) ([]byte, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return nil, os.ErrInvalid
	}
	return os.ReadFile(p)
}
