package policyengine

import (
	"fmt"
	"sync/atomic"

	"github.com/cloudflare/ahocorasick"

	"spectral-mesh/internal/policy"
	"spectral-mesh/internal/rollbuf"
)

// Engine is an immutable Aho–Corasick policy matcher (safe to swap atomically on reload).
type Engine struct {
	matcher   *ahocorasick.Matcher
	forbidden [][]byte
	rules     []policy.Rule
	doc       *policy.Document
}

// New builds an Engine from a validated policy document.
func New(doc *policy.Document) (*Engine, error) {
	if doc == nil {
		return nil, fmt.Errorf("policy document is nil")
	}
	fb := make([][]byte, len(doc.Rules))
	for i, r := range doc.Rules {
		fb[i] = []byte(r.Pattern)
	}
	rules := append([]policy.Rule(nil), doc.Rules...)
	return &Engine{
		matcher:   ahocorasick.NewMatcher(fb),
		forbidden: fb,
		rules:     rules,
		doc:       doc,
	}, nil
}

// Document returns the policy document this engine was built from.
func (e *Engine) Document() *policy.Document {
	if e == nil {
		return nil
	}
	return e.doc
}

// Rules returns a copy of rule metadata (pattern order matches matcher indices).
func (e *Engine) Rules() []policy.Rule {
	if e == nil {
		return nil
	}
	return append([]policy.Rule(nil), e.rules...)
}

// Result is the outcome of scanning a plaintext buffer (host sensor or edge).
type Result struct {
	Matched    bool
	Indices    []int
	Redacted   []byte
	Primary    policy.Rule
	MatchedIDs []string
}

// Scan runs substring policy on buf (e.g. rolling TLS plaintext or HTTP body).
func (e *Engine) Scan(buf []byte) Result {
	if e == nil || len(buf) == 0 {
		return Result{}
	}
	indices, redacted := rollbuf.MatchRuleIndices(e.matcher, buf, e.forbidden)
	if len(indices) == 0 {
		return Result{}
	}
	primary := pickPrimaryRule(indices, e.rules)
	ids := RuleIDs(indices, e.rules)
	return Result{
		Matched:    true,
		Indices:    indices,
		Redacted:   redacted,
		Primary:    primary,
		MatchedIDs: ids,
	}
}

// Holder is an atomic pointer to the current Engine (hot reload).
type Holder struct {
	v atomic.Pointer[Engine]
}

// NewHolder wraps an initial engine.
func NewHolder(initial *Engine) *Holder {
	h := &Holder{}
	h.v.Store(initial)
	return h
}

// Store replaces the active engine.
func (h *Holder) Store(e *Engine) {
	h.v.Store(e)
}

// Load returns the active engine.
func (h *Holder) Load() *Engine {
	return h.v.Load()
}
