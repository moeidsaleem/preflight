package ai

import (
	"context"
	"log/slog"
	"os"
	"strings"
)

// Service is the HTTP-agnostic entry point the API handlers call. It holds no state.
type Service struct {
	ex  Extractor
	m   Matcher
	log *slog.Logger
}

// NewService wires an extractor (nil = feature off) and a matcher (nil = default scorer).
func NewService(ex Extractor, m Matcher, log *slog.Logger) *Service {
	if m == nil {
		m = NewMatcher(MatcherConfig{})
	}
	if log == nil {
		log = slog.Default()
	}
	if c, ok := ex.(*Claude); ok && c == nil {
		ex = nil
	}
	return &Service{ex: ex, m: m, log: log}
}

// NewServiceFromEnv: ANTHROPIC_API_KEY set -> live Claude (AI_MODEL, default claude-sonnet-5-5);
// no key and demoMode -> deterministic Mock (results carry demo=true); otherwise disabled.
func NewServiceFromEnv(getenv func(string) string, demoMode bool, log *slog.Logger) *Service {
	if getenv == nil {
		getenv = os.Getenv
	}
	if log == nil {
		log = slog.Default()
	}
	if c := NewClaude(ClaudeConfig{APIKey: getenv("ANTHROPIC_API_KEY"), Model: strings.TrimSpace(getenv("AI_MODEL")), Logger: log}); c != nil {
		return NewService(c, nil, log)
	}
	if demoMode {
		return NewService(NewMock(), nil, log)
	}
	return NewService(nil, nil, log)
}

// Enabled reports whether extraction is available (live or demo). The web app hides prefill when false.
func (s *Service) Enabled() bool { return s != nil && s.ex != nil }

// Mode is "claude", "demo" or "off" for /version and the UI.
func (s *Service) Mode() string {
	switch s.ex.(type) {
	case nil:
		return "off"
	case *Mock:
		return "demo"
	}
	return "claude"
}

// Extract reads a quote or invoice. Returns ErrDisabled when the feature is off.
func (s *Service) Extract(ctx context.Context, content []byte, contentType, filename string) (*Extraction, error) {
	if !s.Enabled() {
		return nil, ErrDisabled
	}
	return s.ex.Extract(ctx, content, contentType, filename)
}

// SuggestMatches ranks open requests for an extracted invoice. It only proposes: confirming a match
// is a separate, audited human action (POST /finance/invoices/{id}/matches/{requestId}).
func (s *Service) SuggestMatches(ctx context.Context, inv *Extraction, cands []Candidate) ([]Match, error) {
	return s.m.Match(ctx, inv, cands)
}

// ReadAndMatch extracts an invoice then proposes matches from the reader's open requests.
func (s *Service) ReadAndMatch(ctx context.Context, content []byte, contentType, filename string, rd RequestReader) (*Extraction, []Match, error) {
	inv, err := s.Extract(ctx, content, contentType, filename)
	if err != nil {
		return nil, nil, err
	}
	cands, err := rd.OpenForInvoice(ctx)
	if err != nil {
		return inv, nil, err
	}
	ms, err := s.SuggestMatches(ctx, inv, cands)
	return inv, ms, err
}
