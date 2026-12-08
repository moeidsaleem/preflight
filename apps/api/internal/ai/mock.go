package ai

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed testdata/manifest.json
var manifestJSON []byte

type fixture struct {
	File       string      `json:"file"`
	SHA256     string      `json:"sha256"`
	Kind       string      `json:"kind"`
	SeedHint   string      `json:"seed_hint"`
	Injection  bool        `json:"injection"`
	Extraction *Extraction `json:"extraction"`
}

// Mock is a deterministic Extractor for tests and demo mode (no API key). Known fixture files
// return their expected reading; any other document returns one of the six sample readings chosen
// by the file hash, so a demo upload always gives a plausible, repeatable result. Every result has
// Demo=true so the UI can say it is a sample reading.
type Mock struct {
	byHash   map[string]*Extraction
	order    []*Extraction // one per PDF fixture, stable order
	MaxBytes int
}

func NewMock() *Mock {
	var m struct {
		Fixtures []fixture `json:"fixtures"`
	}
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		panic(fmt.Sprintf("ai: bad embedded manifest: %v", err))
	}
	mk := &Mock{byHash: map[string]*Extraction{}, MaxBytes: MaxDocBytes}
	for _, f := range m.Fixtures {
		mk.byHash[f.SHA256] = f.Extraction
		if len(f.File) > 4 && f.File[len(f.File)-4:] == ".pdf" {
			mk.order = append(mk.order, f.Extraction)
		}
	}
	return mk
}

func (m *Mock) Extract(_ context.Context, content []byte, _, _ string) (*Extraction, error) {
	if len(content) == 0 || SniffMediaType(content) == "" {
		return nil, fmt.Errorf("%w: only PDF, PNG, JPEG, WebP and GIF", ErrUnsupported)
	}
	if len(content) > m.MaxBytes {
		return nil, fmt.Errorf("%w: %d bytes", ErrTooLarge, len(content))
	}
	h := sha(content)
	src, ok := m.byHash[h]
	if !ok {
		src = m.order[int(h[0]%16)*len(m.order)/16]
	}
	out := *src
	out.LineItems = append([]LineItem(nil), src.LineItems...)
	out.Flags = append([]Flag(nil), src.Flags...)
	out.Model, out.Demo, out.FileSHA256 = "mock", true, h
	return &out, nil
}
