package app

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Anchor is one published head of the audit chain. Anchors are appended to a file outside the database (AUDIT_ANCHOR_FILE,
// on its own volume) as well as logged, and VerifyAudit compares the chain against every one of them: a rewrite of the
// log, even a consistent one made with the database owner login, has to reproduce each anchored hash at its sequence.
// Each line is signed with the audit key, so the file itself cannot be edited without it.
type Anchor struct {
	At           time.Time `json:"at"`
	Seq          int64     `json:"seq"`
	HeadHash     string    `json:"head_hash"`
	ChainVersion int       `json:"chain_version"`
	KeyedFromSeq int64     `json:"keyed_from_seq"` // the cutover in force when the anchor was written
	MAC          string    `json:"mac"`
}

func (an Anchor) payload() []byte {
	return []byte(fmt.Sprintf("preflight-audit-anchor\n%s\n%d\n%s\n%d\n%d", an.At.UTC().Format(time.RFC3339), an.Seq, an.HeadHash, an.ChainVersion, an.KeyedFromSeq))
}

func (a *App) anchorMAC(an Anchor) string {
	m := hmac.New(sha256.New, a.auditKey())
	m.Write(an.payload())
	return hex.EncodeToString(m.Sum(nil))
}

// AppendAnchor writes the anchor line (create if missing, append only). It is a no-op when no file is configured.
func (a *App) AppendAnchor(v Verification, at time.Time) error {
	if a.Cfg.AuditAnchorFile == "" || !v.OK || v.HeadSeq == 0 {
		return nil
	}
	if a.Cfg.AuditHMACKey == "" {
		return errors.New("anchors are signed with AUDIT_HMAC_KEY, which is not set")
	}
	an := Anchor{At: at.UTC().Truncate(time.Second), Seq: v.HeadSeq, HeadHash: v.HeadHash, ChainVersion: v.ChainVersion, KeyedFromSeq: v.KeyedFromSeq}
	an.MAC = a.anchorMAC(an)
	line, err := json.Marshal(an)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.Cfg.AuditAnchorFile), 0o750); err != nil {
		return err
	}
	f, err := os.OpenFile(a.Cfg.AuditAnchorFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// readAnchors returns the anchors in the file. A line that does not parse or whose signature does not match is an error:
// the file is evidence, so an edited line must not be skipped silently. A missing file is no anchors.
func (a *App) readAnchors() ([]Anchor, error) {
	if a.Cfg.AuditAnchorFile == "" {
		return nil, nil
	}
	f, err := os.Open(a.Cfg.AuditAnchorFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out []Anchor
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for n := 1; sc.Scan(); n++ {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var an Anchor
		if err := json.Unmarshal(sc.Bytes(), &an); err != nil {
			return nil, fmt.Errorf("anchor file line %d is not readable", n)
		}
		if a.Cfg.AuditHMACKey != "" && !hmac.Equal([]byte(an.MAC), []byte(a.anchorMAC(an))) {
			return nil, fmt.Errorf("anchor file line %d does not carry a valid signature", n)
		}
		out = append(out, an)
	}
	return out, sc.Err()
}

// keyedFrom is the first sequence number that must be keyed: the configured value, else the one the first anchor recorded,
// else 1 (a database keyed from its first row). It also reports a configured value that contradicts the anchor file.
func (a *App) keyedFrom(anchors []Anchor) (int64, error) {
	cfg := a.Cfg.AuditKeyedFromSeq
	if len(anchors) == 0 {
		if cfg > 0 {
			return cfg, nil
		}
		return 1, nil
	}
	first := anchors[0].KeyedFromSeq
	if cfg > 0 && first > 0 && cfg != first {
		return 0, fmt.Errorf("AUDIT_KEYED_FROM_SEQ is %d but the anchor file recorded %d", cfg, first)
	}
	if cfg > 0 {
		return cfg, nil
	}
	if first > 0 {
		return first, nil
	}
	return 1, nil
}
