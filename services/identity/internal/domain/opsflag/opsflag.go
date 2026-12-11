// Package opsflag is the catalogue of runtime flags an operator may change
// (GL-ADR-068, contracts/ops/platform-ops.md). A stored row overrides the
// default; a service that cannot read flags keeps its last known values, or
// the defaults.
package opsflag

import (
	"encoding/json"
	"slices"
)

// Kind is the type of a flag value.
type Kind string

// Flag kinds.
const (
	Bool   Kind = "bool"
	Int    Kind = "int"
	Choice Kind = "choice"
)

// Def describes one flag.
type Def struct {
	Key     string   `json:"key"`
	Kind    Kind     `json:"kind"`
	Default any      `json:"default"`
	Choices []string `json:"choices,omitempty"`
	Owner   string   `json:"owner"` // the service that obeys it
	Max     int64    `json:"-"`
	// Perm changes the flag for everyone; ScopedPerm for one community or
	// channel (empty: not scopable).
	Perm       string   `json:"-"`
	ScopedPerm string   `json:"-"`
	Scopes     []string `json:"scopes,omitempty"`
}

// Permissions that change flags.
const (
	PermConfig   = "platform.config.edit"
	PermStop     = "ai.emergency.stop"
	PermProvider = "ai.provider.toggle"
	PermBudget   = "ai.budget.adjust"
	PermPolicy   = "ai.policy.edit"
)

// Flag keys read in process by Identity.
const (
	Registration = "platform.registration.enabled"
	GoogleSignIn = "platform.google_signin.enabled"
)

func feature(name, owner, scopedPerm string, scopes ...string) Def {
	return Def{Key: "ai.feature." + name, Kind: Bool, Default: true, Owner: owner, Perm: PermStop, ScopedPerm: scopedPerm, Scopes: scopes}
}

var defs = []Def{
	{Key: Registration, Kind: Bool, Default: true, Owner: "identity", Perm: PermConfig},
	{Key: GoogleSignIn, Kind: Bool, Default: true, Owner: "identity", Perm: PermConfig},
	{Key: "platform.live.enabled", Kind: Bool, Default: true, Owner: "broadcast", Perm: PermConfig},
	{Key: "platform.payments.enabled", Kind: Bool, Default: true, Owner: "payment", Perm: PermConfig},
	{Key: "platform.gifts.enabled", Kind: Bool, Default: true, Owner: "commerce", Perm: PermConfig},

	{Key: "ai.enabled", Kind: Bool, Default: true, Owner: "ai", Perm: PermStop},
	feature("search", "search", ""),
	feature("qa", "qa", ""),
	feature("catchup", "catchup", ""),
	feature("interpreter", "interpreter", "ai.interpreter.disable", "community", "channel"),
	feature("voice_memory", "voice-memory", "ai.voicememory.disable", "community", "channel"),
	feature("lens", "lens", "ai.lens.disable", "community", "channel"),
	{Key: "ai.provider.ollama", Kind: Bool, Default: true, Owner: "ai", Perm: PermProvider},
	{Key: "ai.provider.meta", Kind: Bool, Default: true, Owner: "ai", Perm: PermProvider},
	// 0 or no row: the cap each AI service is configured with.
	{Key: "ai.budget.monthly_tokens", Kind: Int, Default: 0, Max: 1_000_000_000, Owner: "ai", Perm: PermBudget, ScopedPerm: PermBudget, Scopes: []string{"community"}},
	// The order a model chain is tried in, and whether content may leave
	// the platform at all (local_only).
	{Key: "ai.policy.routing", Kind: Choice, Default: "configured", Choices: []string{"configured", "local_first", "local_only"}, Owner: "ai", Perm: PermPolicy},
}

// All lists the catalogue.
func All() []Def { return slices.Clone(defs) }

// Lookup finds a flag by key.
func Lookup(key string) (Def, bool) {
	for _, d := range defs {
		if d.Key == key {
			return d, true
		}
	}
	return Def{}, false
}

// ValidScope reports whether the flag may be set for scope.
func (d Def) ValidScope(scope string) bool {
	return scope == "global" || slices.Contains(d.Scopes, scope)
}

// Encode checks a value against the flag's kind and returns its JSON.
func (d Def) Encode(v any) ([]byte, bool) {
	switch d.Kind {
	case Bool:
		if b, ok := v.(bool); ok {
			return json.RawMessage(map[bool]string{true: "true", false: "false"}[b]), true
		}
	case Int:
		if f, ok := v.(float64); ok && f == float64(int64(f)) && f >= 0 && int64(f) <= d.Max {
			out, err := json.Marshal(int64(f))
			return out, err == nil
		}
	case Choice:
		if s, ok := v.(string); ok && slices.Contains(d.Choices, s) {
			out, err := json.Marshal(s)
			return out, err == nil
		}
	}
	return nil, false
}
