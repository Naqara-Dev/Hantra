package store

import (
	"database/sql"
	"encoding/json"
	"errors"
)

type Server struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	User            string `json:"user"`
	AuthType        string `json:"authType"`
	KeyRef          string `json:"-"`
	PublicKey       string `json:"publicKey"`
	HostKey         string `json:"-"`
	HostFingerprint string `json:"hostFingerprint"`
	KeyInstalled    bool   `json:"keyInstalled"`
	OS              string `json:"os"`
	Arch            string `json:"arch"`
	RAMMB           int    `json:"ramMb"`
	DiskFreeMB      int    `json:"diskFreeMb"`
	DiskTotalMB     int    `json:"diskTotalMb"`
	DockerInstalled bool   `json:"dockerInstalled"`
	DockerVersion   string `json:"dockerVersion"`
	LastCheckedAt   int64  `json:"lastCheckedAt"`
	CreatedAt       int64  `json:"createdAt"`
	// ProxyPort > 0: kamal-proxy listens on 127.0.0.1:ProxyPort behind the
	// server's own web server instead of on ports 80 and 443.
	ProxyPort int `json:"proxyPort"`
}

const serverCols = `id, name, host, port, user, auth_type, key_ref, public_key, host_key, host_fingerprint, key_installed,
 os, arch, ram_mb, disk_free_mb, disk_total_mb, docker_installed, docker_version, last_checked_at, created_at, proxy_port`

func scanServer(sc interface{ Scan(...any) error }) (*Server, error) {
	var s Server
	var ki, di int
	err := sc.Scan(&s.ID, &s.Name, &s.Host, &s.Port, &s.User, &s.AuthType, &s.KeyRef, &s.PublicKey, &s.HostKey,
		&s.HostFingerprint, &ki, &s.OS, &s.Arch, &s.RAMMB, &s.DiskFreeMB, &s.DiskTotalMB, &di, &s.DockerVersion,
		&s.LastCheckedAt, &s.CreatedAt, &s.ProxyPort)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	s.KeyInstalled, s.DockerInstalled = ki == 1, di == 1
	return &s, err
}

func (s *Store) Servers() ([]*Server, error) {
	rows, err := s.DB.Query(`SELECT ` + serverCols + ` FROM servers ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Server{}
	for rows.Next() {
		sv, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sv)
	}
	return out, rows.Err()
}

func (s *Store) Server(id string) (*Server, error) {
	return scanServer(s.DB.QueryRow(`SELECT `+serverCols+` FROM servers WHERE id = ?`, id))
}

func (s *Store) SaveServer(v *Server) error {
	_, err := s.DB.Exec(`INSERT INTO servers (`+serverCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET name=excluded.name, host=excluded.host, port=excluded.port, user=excluded.user,
 auth_type=excluded.auth_type, key_ref=excluded.key_ref, public_key=excluded.public_key, host_key=excluded.host_key,
 host_fingerprint=excluded.host_fingerprint, key_installed=excluded.key_installed, os=excluded.os, arch=excluded.arch,
 ram_mb=excluded.ram_mb, disk_free_mb=excluded.disk_free_mb, disk_total_mb=excluded.disk_total_mb,
 docker_installed=excluded.docker_installed, docker_version=excluded.docker_version, last_checked_at=excluded.last_checked_at,
 proxy_port=excluded.proxy_port`,
		v.ID, v.Name, v.Host, v.Port, v.User, v.AuthType, v.KeyRef, v.PublicKey, v.HostKey, v.HostFingerprint,
		b2i(v.KeyInstalled), v.OS, v.Arch, v.RAMMB, v.DiskFreeMB, v.DiskTotalMB, b2i(v.DockerInstalled), v.DockerVersion,
		v.LastCheckedAt, v.CreatedAt, v.ProxyPort)
	return err
}

func (s *Store) DeleteServer(id string) error {
	_, err := s.DB.Exec(`DELETE FROM servers WHERE id = ?`, id)
	return err
}

// Git credentials

type GitCredential struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Host      string `json:"host"`
	Username  string `json:"username"`
	PublicKey string `json:"publicKey"`
	Provider  string `json:"provider"` // github | gitlab | bitbucket | azure | gitea | other
	CACert    string `json:"caCert"`   // PEM of a private CA, for company git servers
	SecretRef string `json:"-"`
	CreatedAt int64  `json:"createdAt"`
}

func (s *Store) GitCredentials() ([]*GitCredential, error) {
	rows, err := s.DB.Query(`SELECT id, name, kind, host, username, public_key, provider, ca_cert, secret_ref, created_at FROM git_credentials ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*GitCredential{}
	for rows.Next() {
		var g GitCredential
		if err := rows.Scan(&g.ID, &g.Name, &g.Kind, &g.Host, &g.Username, &g.PublicKey, &g.Provider, &g.CACert, &g.SecretRef, &g.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &g)
	}
	return out, rows.Err()
}

func (s *Store) GitCredential(id string) (*GitCredential, error) {
	var g GitCredential
	err := s.DB.QueryRow(`SELECT id, name, kind, host, username, public_key, provider, ca_cert, secret_ref, created_at FROM git_credentials WHERE id = ?`, id).
		Scan(&g.ID, &g.Name, &g.Kind, &g.Host, &g.Username, &g.PublicKey, &g.Provider, &g.CACert, &g.SecretRef, &g.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &g, err
}

func (s *Store) SaveGitCredential(g *GitCredential) error {
	_, err := s.DB.Exec(`INSERT INTO git_credentials (id, name, kind, host, username, public_key, provider, ca_cert, secret_ref, created_at)
VALUES (?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name, host=excluded.host, username=excluded.username,
provider=excluded.provider, ca_cert=excluded.ca_cert`,
		g.ID, g.Name, g.Kind, g.Host, g.Username, g.PublicKey, g.Provider, g.CACert, g.SecretRef, g.CreatedAt)
	return err
}

func (s *Store) DeleteGitCredential(id string) error {
	_, err := s.DB.Exec(`DELETE FROM git_credentials WHERE id = ?`, id)
	return err
}

// Projects

type Project struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	SourceType      string            `json:"sourceType"`
	LocalPath       string            `json:"localPath"`
	GitURL          string            `json:"gitUrl"`
	GitBranch       string            `json:"gitBranch"`
	GitCredRef      string            `json:"gitCredRef"`
	Image           string            `json:"image"` // prebuilt image (source_type image)
	Framework       string            `json:"framework"`
	PackageManager  string            `json:"packageManager"`
	AppPort         int               `json:"appPort"`
	HealthcheckPath string            `json:"healthcheckPath"`
	DockerfileMode  string            `json:"dockerfileMode"`
	ManagedFiles    map[string]string `json:"-"`
	CreatedAt       int64             `json:"createdAt"`
}

const projectCols = `id, name, source_type, local_path, git_url, git_branch, git_cred_ref, framework, package_manager,
 app_port, healthcheck_path, dockerfile_mode, managed_files, created_at, image`

func scanProject(sc interface{ Scan(...any) error }) (*Project, error) {
	var p Project
	var mf string
	err := sc.Scan(&p.ID, &p.Name, &p.SourceType, &p.LocalPath, &p.GitURL, &p.GitBranch, &p.GitCredRef, &p.Framework,
		&p.PackageManager, &p.AppPort, &p.HealthcheckPath, &p.DockerfileMode, &mf, &p.CreatedAt, &p.Image)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.ManagedFiles = map[string]string{}
	_ = json.Unmarshal([]byte(mf), &p.ManagedFiles)
	return &p, nil
}

func (s *Store) Projects() ([]*Project, error) {
	rows, err := s.DB.Query(`SELECT ` + projectCols + ` FROM projects ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) Project(id string) (*Project, error) {
	return scanProject(s.DB.QueryRow(`SELECT `+projectCols+` FROM projects WHERE id = ?`, id))
}

func (s *Store) SaveProject(p *Project) error {
	if p.ManagedFiles == nil {
		p.ManagedFiles = map[string]string{}
	}
	mf, _ := json.Marshal(p.ManagedFiles)
	_, err := s.DB.Exec(`INSERT INTO projects (`+projectCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET name=excluded.name, source_type=excluded.source_type, local_path=excluded.local_path, image=excluded.image,
 git_url=excluded.git_url, git_branch=excluded.git_branch, git_cred_ref=excluded.git_cred_ref, framework=excluded.framework,
 package_manager=excluded.package_manager, app_port=excluded.app_port, healthcheck_path=excluded.healthcheck_path,
 dockerfile_mode=excluded.dockerfile_mode, managed_files=excluded.managed_files`,
		p.ID, p.Name, p.SourceType, p.LocalPath, p.GitURL, p.GitBranch, p.GitCredRef, p.Framework, p.PackageManager,
		p.AppPort, p.HealthcheckPath, p.DockerfileMode, string(mf), p.CreatedAt, p.Image)
	return err
}

func (s *Store) DeleteProject(id string) error {
	_, err := s.DB.Exec(`DELETE FROM projects WHERE id = ?`, id)
	return err
}

// Targets

type Target struct {
	ID             string            `json:"id"`
	ProjectID      string            `json:"projectId"`
	ServerID       string            `json:"serverId"`
	ServiceName    string            `json:"serviceName"`
	Domain         string            `json:"domain"`
	SSL            bool              `json:"ssl"`
	EnvClear       map[string]string `json:"envClear"`
	SecretKeys     []string          `json:"secretKeys"`
	SetupDone      bool              `json:"setupDone"`
	CurrentVersion string            `json:"currentVersion"`
	CreatedAt      int64             `json:"createdAt"`
	// RegistryPort is the local registry port of the first deploy, 0 before.
	RegistryPort int `json:"registryPort"`
}

const targetCols = `id, project_id, server_id, service_name, domain, ssl, env_clear, secret_keys, setup_done, current_version, created_at, registry_port`

func scanTarget(sc interface{ Scan(...any) error }) (*Target, error) {
	var t Target
	var ssl, setup int
	var ec, sk string
	err := sc.Scan(&t.ID, &t.ProjectID, &t.ServerID, &t.ServiceName, &t.Domain, &ssl, &ec, &sk, &setup, &t.CurrentVersion, &t.CreatedAt, &t.RegistryPort)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	t.SSL, t.SetupDone = ssl == 1, setup == 1
	t.EnvClear = map[string]string{}
	t.SecretKeys = []string{}
	_ = json.Unmarshal([]byte(ec), &t.EnvClear)
	_ = json.Unmarshal([]byte(sk), &t.SecretKeys)
	return &t, nil
}

func (s *Store) TargetsForProject(projectID string) ([]*Target, error) {
	return s.queryTargets(`SELECT `+targetCols+` FROM targets WHERE project_id = ? ORDER BY created_at`, projectID)
}

func (s *Store) TargetsForServer(serverID string) ([]*Target, error) {
	return s.queryTargets(`SELECT `+targetCols+` FROM targets WHERE server_id = ? ORDER BY created_at`, serverID)
}

func (s *Store) queryTargets(q string, args ...any) ([]*Target, error) {
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Target{}
	for rows.Next() {
		t, err := scanTarget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) Target(id string) (*Target, error) {
	return scanTarget(s.DB.QueryRow(`SELECT `+targetCols+` FROM targets WHERE id = ?`, id))
}

func (s *Store) SaveTarget(t *Target) error {
	if t.EnvClear == nil {
		t.EnvClear = map[string]string{}
	}
	if t.SecretKeys == nil {
		t.SecretKeys = []string{}
	}
	ec, _ := json.Marshal(t.EnvClear)
	sk, _ := json.Marshal(t.SecretKeys)
	_, err := s.DB.Exec(`INSERT INTO targets (`+targetCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET server_id=excluded.server_id, service_name=excluded.service_name, domain=excluded.domain,
 ssl=excluded.ssl, env_clear=excluded.env_clear, secret_keys=excluded.secret_keys, setup_done=excluded.setup_done,
 current_version=excluded.current_version, registry_port=excluded.registry_port`,
		t.ID, t.ProjectID, t.ServerID, t.ServiceName, t.Domain, b2i(t.SSL), string(ec), string(sk), b2i(t.SetupDone), t.CurrentVersion, t.CreatedAt, t.RegistryPort)
	return err
}

// Deploy runs

type Stage struct {
	Key        string `json:"key"`
	Status     string `json:"status"` // pending | running | done | failed
	StartedAt  int64  `json:"startedAt"`
	FinishedAt int64  `json:"finishedAt"`
}

type Run struct {
	ID          string            `json:"id"`
	TargetID    string            `json:"targetId"`
	Kind        string            `json:"kind"`
	Version     string            `json:"version"`
	CommitInfo  string            `json:"commitInfo"`
	Status      string            `json:"status"`
	Stage       string            `json:"stage"`
	ErrorCode   string            `json:"errorCode"`
	ErrorParams map[string]string `json:"errorParams"`
	LogPath     string            `json:"-"`
	Stages      []Stage           `json:"stages"`
	StartedAt   int64             `json:"startedAt"`
	FinishedAt  int64             `json:"finishedAt"`
	// Filled by joins for list views.
	ProjectID   string `json:"projectId"`
	ProjectName string `json:"projectName"`
	ServerName  string `json:"serverName"`
}

const runCols = `r.id, r.target_id, r.kind, r.version, r.commit_info, r.status, r.stage, r.error_code, r.error_params, r.log_path, r.stages, r.started_at, r.finished_at,
 COALESCE(p.id, ''), COALESCE(p.name, ''), COALESCE(s.name, '')`
const runFrom = ` FROM deploy_runs r LEFT JOIN targets t ON t.id = r.target_id LEFT JOIN projects p ON p.id = t.project_id LEFT JOIN servers s ON s.id = t.server_id`

func scanRun(sc interface{ Scan(...any) error }) (*Run, error) {
	var r Run
	var ep, st string
	err := sc.Scan(&r.ID, &r.TargetID, &r.Kind, &r.Version, &r.CommitInfo, &r.Status, &r.Stage, &r.ErrorCode, &ep, &r.LogPath, &st,
		&r.StartedAt, &r.FinishedAt, &r.ProjectID, &r.ProjectName, &r.ServerName)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.ErrorParams = map[string]string{}
	r.Stages = []Stage{}
	_ = json.Unmarshal([]byte(ep), &r.ErrorParams)
	_ = json.Unmarshal([]byte(st), &r.Stages)
	return &r, nil
}

func (s *Store) Run(id string) (*Run, error) {
	return scanRun(s.DB.QueryRow(`SELECT `+runCols+runFrom+` WHERE r.id = ?`, id))
}

type RunFilter struct {
	ProjectID string `json:"projectId"`
	TargetID  string `json:"targetId"`
	Status    string `json:"status"`
	Limit     int    `json:"limit"`
}

func (s *Store) Runs(f RunFilter) ([]*Run, error) {
	q := `SELECT ` + runCols + runFrom + ` WHERE 1=1`
	var args []any
	if f.ProjectID != "" {
		q += ` AND p.id = ?`
		args = append(args, f.ProjectID)
	}
	if f.TargetID != "" {
		q += ` AND r.target_id = ?`
		args = append(args, f.TargetID)
	}
	if f.Status != "" {
		q += ` AND r.status = ?`
		args = append(args, f.Status)
	}
	if f.Limit <= 0 {
		f.Limit = 200
	}
	q += ` ORDER BY r.started_at DESC LIMIT ?`
	args = append(args, f.Limit)
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) SaveRun(r *Run) error {
	if r.ErrorParams == nil {
		r.ErrorParams = map[string]string{}
	}
	if r.Stages == nil {
		r.Stages = []Stage{}
	}
	ep, _ := json.Marshal(r.ErrorParams)
	st, _ := json.Marshal(r.Stages)
	_, err := s.DB.Exec(`INSERT INTO deploy_runs (id, target_id, kind, version, commit_info, status, stage, error_code, error_params, log_path, stages, started_at, finished_at)
VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET version=excluded.version, commit_info=excluded.commit_info,
 status=excluded.status, stage=excluded.stage, error_code=excluded.error_code, error_params=excluded.error_params,
 stages=excluded.stages, finished_at=excluded.finished_at`,
		r.ID, r.TargetID, r.Kind, r.Version, r.CommitInfo, r.Status, r.Stage, r.ErrorCode, string(ep), r.LogPath, string(st), r.StartedAt, r.FinishedAt)
	return err
}

// MarkInterruptedRuns flags runs left "running" by a crash or forced quit.
func (s *Store) MarkInterruptedRuns(now int64) error {
	_, err := s.DB.Exec(`UPDATE deploy_runs SET status = 'cancelled', finished_at = ? WHERE status = 'running'`, now)
	return err
}

// Vault rows

type VaultRow struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Scope      string `json:"scope"`
	Name       string `json:"name"`
	Hint       string `json:"hint"`
	Nonce      []byte `json:"-"`
	Ciphertext []byte `json:"-"`
	CreatedAt  int64  `json:"createdAt"`
	UpdatedAt  int64  `json:"updatedAt"`
	RevealedAt int64  `json:"revealedAt"`
}

const vaultCols = `id, kind, scope, name, hint, nonce, ciphertext, created_at, updated_at, COALESCE(revealed_at, 0)`

func scanVault(sc interface{ Scan(...any) error }) (*VaultRow, error) {
	var v VaultRow
	err := sc.Scan(&v.ID, &v.Kind, &v.Scope, &v.Name, &v.Hint, &v.Nonce, &v.Ciphertext, &v.CreatedAt, &v.UpdatedAt, &v.RevealedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &v, err
}

func (s *Store) VaultRow(id string) (*VaultRow, error) {
	return scanVault(s.DB.QueryRow(`SELECT `+vaultCols+` FROM vault_items WHERE id = ?`, id))
}

func (s *Store) VaultRowByName(scope, name string) (*VaultRow, error) {
	return scanVault(s.DB.QueryRow(`SELECT `+vaultCols+` FROM vault_items WHERE scope = ? AND name = ?`, scope, name))
}

func (s *Store) VaultRows(scopePrefix string) ([]*VaultRow, error) {
	rows, err := s.DB.Query(`SELECT `+vaultCols+` FROM vault_items WHERE scope LIKE ? ORDER BY scope, name`, scopePrefix+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*VaultRow{}
	for rows.Next() {
		v, err := scanVault(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) SaveVaultRow(v *VaultRow) error {
	_, err := s.DB.Exec(`INSERT INTO vault_items (id, kind, scope, name, hint, nonce, ciphertext, created_at, updated_at)
VALUES (?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET hint=excluded.hint, nonce=excluded.nonce,
 ciphertext=excluded.ciphertext, updated_at=excluded.updated_at, name=excluded.name`,
		v.ID, v.Kind, v.Scope, v.Name, v.Hint, v.Nonce, v.Ciphertext, v.CreatedAt, v.UpdatedAt)
	return err
}

func (s *Store) TouchVaultRevealed(id string, at int64) error {
	_, err := s.DB.Exec(`UPDATE vault_items SET revealed_at = ? WHERE id = ?`, at, id)
	return err
}

func (s *Store) DeleteVaultRow(id string) error {
	_, err := s.DB.Exec(`DELETE FROM vault_items WHERE id = ?`, id)
	return err
}

func (s *Store) DeleteVaultScope(scope string) error {
	_, err := s.DB.Exec(`DELETE FROM vault_items WHERE scope = ?`, scope)
	return err
}

// Git host keys pinned on first use (trust confirmed by the user).

func (s *Store) GitHostKeys() (map[string]string, error) {
	rows, err := s.DB.Query(`SELECT host, key FROM git_host_keys`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var h, k string
		if err := rows.Scan(&h, &k); err != nil {
			return nil, err
		}
		out[h] = k
	}
	return out, rows.Err()
}

func (s *Store) SaveGitHostKey(host, key string, at int64) error {
	_, err := s.DB.Exec(`INSERT INTO git_host_keys (host, key, created_at) VALUES (?,?,?)
ON CONFLICT(host) DO UPDATE SET key=excluded.key, created_at=excluded.created_at`, host, key, at)
	return err
}
