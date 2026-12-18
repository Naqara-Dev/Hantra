package portal

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"reflect"
	"runtime/debug"

	"hantra/internal/apperr"
)

// blocked lists calls that only make sense, or are only safe, on the
// computer itself: native file pickers, paths on the host, showing secret
// values and changing who may reach Hantra.
var blocked = map[string]bool{
	"System.PickFolder":        true,
	"System.PickFile":          true,
	"System.LocalKeys":         true, // keys on the host, not the browser's computer
	"System.CompleteFolder":    true, // folders on the host
	"System.SuggestFolders":    true,
	"System.SetPortal":         true,
	"System.SetPortalPassword": true,
	"System.ApplyUpdate":       true, // replaces the app on the host
	"Projects.ParseDotenv":     true, // a path on this computer
	"Projects.EnvFiles":        true, // files on this computer
	"Projects.InspectFolder":   true, // a path on this computer
	"Projects.RevealSecret":    true,
	"Vault.Reveal":             true,
	"Vault.UseKeychain":        true,
	"Vault.SetPassphrase":      true, // could lock the owner out of the vault
	"Vault.SetAutoLock":        true,
	"Servers.TrustHostKey":     true, // accepting a changed server identity
}

// Guard checks a call's arguments; see app.Bundle.PortalGuard.
type Guard func(method string, args []any) error

// blockedSettings are settings only the computer itself may change.
var blockedSettings = map[string]bool{"mcp_level": true, "mcp_confirm": true}

var (
	ctxType = reflect.TypeFor[context.Context]()
	errType = reflect.TypeFor[error]()
)

type method struct {
	fn     reflect.Value
	ctx    bool
	params []reflect.Type
}

type dispatcher struct {
	m     map[string]method
	guard Guard
}

// newDispatcher indexes every exported method of the given services by
// "Service.Method", the same names the frontend bindings use.
func newDispatcher(services map[string]any, guard Guard) *dispatcher {
	d := &dispatcher{m: map[string]method{}, guard: guard}
	for name, svc := range services {
		v := reflect.ValueOf(svc)
		t := v.Type()
		for i := 0; i < t.NumMethod(); i++ {
			mt := t.Method(i)
			fn := v.Method(i)
			ft := fn.Type()
			m := method{fn: fn}
			start := 0
			if ft.NumIn() > 0 && ft.In(0) == ctxType {
				m.ctx = true
				start = 1
			}
			for j := start; j < ft.NumIn(); j++ {
				m.params = append(m.params, ft.In(j))
			}
			if ft.NumOut() > 2 || (ft.NumOut() == 2 && ft.Out(1) != errType) {
				continue
			}
			d.m[name+"."+mt.Name] = m
		}
	}
	return d
}

func badCall(field string) error {
	return apperr.New(apperr.Invalid, "field", field, "reason", "format")
}

// call runs one method. Arguments arrive as JSON, one entry per parameter.
func (d *dispatcher) call(ctx context.Context, name string, args []json.RawMessage) (result any, err error) {
	if blocked[name] {
		return nil, apperr.New(apperr.PortalBlocked)
	}
	m, ok := d.m[name]
	if !ok {
		return nil, apperr.New(apperr.NotFound, "what", "method")
	}
	if len(args) != len(m.params) {
		return nil, badCall("args")
	}
	in := make([]reflect.Value, 0, len(args)+1)
	if m.ctx {
		in = append(in, reflect.ValueOf(ctx))
	}
	for i, raw := range args {
		p := reflect.New(m.params[i])
		if err := json.Unmarshal(raw, p.Interface()); err != nil {
			return nil, badCall("args")
		}
		in = append(in, p.Elem())
	}
	if name == "System.SetSetting" && len(args) > 0 && blockedSettings[in[len(in)-len(args)].String()] {
		return nil, apperr.New(apperr.PortalBlocked)
	}
	if d.guard != nil {
		plain := make([]any, 0, len(args))
		for _, v := range in[len(in)-len(args):] {
			plain = append(plain, v.Interface())
		}
		if err := d.guard(name, plain); err != nil {
			return nil, err
		}
	}
	defer func() {
		if r := recover(); r != nil {
			log.Printf("portal: %s panicked: %v\n%s", name, r, debug.Stack())
			result, err = nil, apperr.New(apperr.Unknown)
		}
	}()
	out := m.fn.Call(in)
	switch len(out) {
	case 0:
		return nil, nil
	case 1:
		if out[0].Type() == errType {
			if e, _ := out[0].Interface().(error); e != nil {
				return nil, e
			}
			return nil, nil
		}
		return out[0].Interface(), nil
	default:
		if e, _ := out[1].Interface().(error); e != nil {
			return nil, e
		}
		return out[0].Interface(), nil
	}
}

func (d *dispatcher) String() string { return fmt.Sprintf("%d methods", len(d.m)) }
