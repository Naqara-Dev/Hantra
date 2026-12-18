// Package apperr defines the error codes Hantra returns to the frontend.
//
// The backend never sends sentences to the UI. It sends a code plus
// parameters, and the frontend translates them (see frontend/messages).
package apperr

import (
	"context"
	"errors"
	"fmt"
)

type Code string

const (
	DockerNotInstalled   Code = "DOCKER_NOT_INSTALLED"
	DockerNotRunning     Code = "DOCKER_NOT_RUNNING"
	UpdateCheckFailed    Code = "UPDATE_CHECK_FAILED"
	UpdateNone           Code = "UPDATE_NONE"
	UpdateManual         Code = "UPDATE_MANUAL"
	UpdateBusy           Code = "UPDATE_BUSY"
	UpdateChecksum       Code = "UPDATE_CHECKSUM"
	UpdateDownloadFailed Code = "UPDATE_DOWNLOAD_FAILED"
	UpdateNoPermission   Code = "UPDATE_NO_PERMISSION"
	UpdateInstallFailed  Code = "UPDATE_INSTALL_FAILED"
	VersionGone          Code = "VERSION_GONE"
	AppNotRunning        Code = "APP_NOT_RUNNING"
	RemoteDockerDenied   Code = "REMOTE_DOCKER_DENIED"
	KamalImageMissing    Code = "KAMAL_IMAGE_MISSING"
	SSHUnreachable       Code = "SSH_UNREACHABLE"
	SSHAuthFailed        Code = "SSH_AUTH_FAILED"
	SSHPasswordRejected  Code = "SSH_PASSWORD_REJECTED" // params: user, host
	HostKeyChanged       Code = "HOST_KEY_CHANGED"
	HostKeyUnknown       Code = "HOST_KEY_UNKNOWN"
	PortInUse            Code = "PORT_IN_USE"
	BuildFailed          Code = "BUILD_FAILED"
	ArchMismatch         Code = "ARCH_MISMATCH"
	HealthcheckFailed    Code = "HEALTHCHECK_FAILED"
	DiskFull             Code = "DISK_FULL"
	DeployLocked         Code = "DEPLOY_LOCKED"
	DNSNotPointed        Code = "DNS_NOT_POINTED"
	DeployCancelled      Code = "DEPLOY_CANCELLED"
	VaultLocked          Code = "VAULT_LOCKED"
	VaultBadPassphrase   Code = "VAULT_BAD_PASSPHRASE"
	VaultNotInitialized  Code = "VAULT_NOT_INITIALIZED"
	KeychainUnavailable  Code = "KEYCHAIN_UNAVAILABLE"
	KeyPassphraseNeeded  Code = "KEY_PASSPHRASE_REQUIRED"
	KeyInvalid           Code = "KEY_INVALID"
	ConfigForeign        Code = "CONFIG_FOREIGN"
	ConfigEdited         Code = "CONFIG_EDITED"
	ConfigLink           Code = "CONFIG_LINK" // params: path; a link where Hantra writes
	RegistryPortBusy     Code = "REGISTRY_PORT_BUSY"
	RegistryPortTaken    Code = "REGISTRY_PORT_TAKEN" // params: port, want
	ServiceTaken         Code = "SERVICE_TAKEN"       // params: service; another Kamal app on the server uses it
	ProxyModeLocked      Code = "PROXY_MODE_LOCKED"   // kamal-proxy already runs with the other port setup
	ProxyPortTaken       Code = "PROXY_PORT_TAKEN"    // the chosen shared port is used; params: port, free
	GitAuthFailed        Code = "GIT_AUTH_FAILED"
	GitFailed            Code = "GIT_FAILED"
	GitUnreachable       Code = "GIT_UNREACHABLE"
	GitTLSUntrusted      Code = "GIT_TLS_UNTRUSTED"
	GitRepoNotFound      Code = "GIT_REPO_NOT_FOUND"
	GitBranchNotFound    Code = "GIT_BRANCH_NOT_FOUND"
	GitEmptyRepo         Code = "GIT_EMPTY_REPO"
	InUse                Code = "IN_USE"
	NotFound             Code = "NOT_FOUND"
	Invalid              Code = "INVALID_INPUT"
	Busy                 Code = "BUSY"
	RemoteDockerMissing  Code = "REMOTE_DOCKER_MISSING"
	ServerNotReady       Code = "SERVER_NOT_READY"
	FolderMissing        Code = "FOLDER_MISSING"
	Unknown              Code = "UNKNOWN"

	// Web portal
	PortalSignIn      Code = "PORTAL_SIGN_IN"      // no session, or it expired
	PortalBadPassword Code = "PORTAL_BAD_PASSWORD" // wrong portal password
	PortalThrottled   Code = "PORTAL_THROTTLED"    // too many attempts; params: seconds
	PortalBlocked     Code = "PORTAL_BLOCKED"      // only available on the computer itself
	PortalPortBusy    Code = "PORTAL_PORT_BUSY"    // params: port
	PortalNoPassword  Code = "PORTAL_NO_PASSWORD"  // set a password before turning it on
)

// Error is serialised to JSON and arrives in the frontend as error.cause.
type Error struct {
	Code   Code              `json:"code"`
	Params map[string]string `json:"params,omitempty"`
	// Detail is technical text for the "technical details" disclosure.
	// It must already be redacted.
	Detail string `json:"detail,omitempty"`
	cause  error
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Detail)
	}
	return string(e.Code)
}

func (e *Error) Unwrap() error { return e.cause }

// With returns a copy of e with an extra parameter.
func (e *Error) With(key, value string) *Error {
	c := *e
	c.Params = map[string]string{}
	for k, v := range e.Params {
		c.Params[k] = v
	}
	c.Params[key] = value
	return &c
}

func New(code Code, kv ...string) *Error {
	e := &Error{Code: code}
	if len(kv) > 0 {
		e.Params = map[string]string{}
		for i := 0; i+1 < len(kv); i += 2 {
			e.Params[kv[i]] = kv[i+1]
		}
	}
	return e
}

func Wrap(code Code, cause error, kv ...string) *Error {
	e := New(code, kv...)
	e.cause = cause
	if cause != nil {
		e.Detail = cause.Error()
	}
	return e
}

// From converts any error into an *Error. Unknown errors become UNKNOWN.
func From(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	if errors.Is(err, context.Canceled) {
		return Wrap(DeployCancelled, err)
	}
	return Wrap(Unknown, err)
}

func Is(err error, code Code) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}
