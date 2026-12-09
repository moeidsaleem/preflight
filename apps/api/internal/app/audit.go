package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const genesisHash = "0000000000000000000000000000000000000000000000000000000000000000"

// AuditInput describes one business fact. It is written in the same transaction as the change it records.
type AuditInput struct {
	ActorID      string
	ActorRole    string
	OnBehalfOfID string
	Action       string // request.submitted, step.approved, policy.created ...
	EntityType   string
	EntityID     string
	RequestID    string
	Summary      string
	Data         map[string]any
}

type canonicalRow struct {
	ID         string          `json:"id"`
	TS         string          `json:"ts"`
	ActorID    string          `json:"actor_id"`
	ActorRole  string          `json:"actor_role"`
	OnBehalfOf string          `json:"on_behalf_of"`
	Action     string          `json:"action"`
	EntityType string          `json:"entity_type"`
	EntityID   string          `json:"entity_id"`
	RequestID  string          `json:"request_id"`
	Summary    string          `json:"summary"`
	Data       json.RawMessage `json:"data"`
}

func tsString(t time.Time) string {
	return t.UTC().Truncate(time.Microsecond).Format("2006-01-02T15:04:05.000000Z")
}

// canonicalJSON re-encodes any JSON with sorted keys and untouched numbers, so the hash does not depend on
// how Postgres jsonb formats it back.
func canonicalJSON(raw []byte) ([]byte, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return []byte("{}"), nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// Chain versions. 1 is the original unkeyed SHA-256 chain; rows written before AUDIT_HMAC_KEY existed stay on it.
// 2 is HMAC-SHA256 under AUDIT_HMAC_KEY. The first version 2 row covers the last version 1 hash through its prev_hash,
// so the legacy rows cannot be rewritten without the key either (the head they end in is bound by a keyed MAC).
const (
	chainLegacy = 1
	chainHMAC   = 2
)

func rowBytes(prev string, row canonicalRow) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(row); err != nil {
		return nil, err
	}
	return []byte(prev + "\n" + buf.String()), nil
}

func chainHash(prev string, row canonicalRow) (string, error) {
	b, err := rowBytes(prev, row)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func chainMAC(key []byte, prev string, row canonicalRow) (string, error) {
	b, err := rowBytes(prev, row)
	if err != nil {
		return "", err
	}
	m := hmac.New(sha256.New, key)
	m.Write([]byte("preflight-audit-v2\n"))
	m.Write(b)
	return hex.EncodeToString(m.Sum(nil)), nil
}

func (a *App) auditKey() []byte { return []byte(a.Cfg.AuditHMACKey) }

// chainVersion is what new rows are written with: keyed when a key is configured (the binary refuses to start
// without one outside demo and dev), unkeyed only in tests that build an App with no key.
func (a *App) chainVersion() int {
	if a.Cfg.AuditHMACKey != "" {
		return chainHMAC
	}
	return chainLegacy
}

// Audit appends to the hash chain. An advisory lock keeps the chain strictly ordered across concurrent commands.
func (a *App) Audit(ctx context.Context, tx pgx.Tx, in AuditInput) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7001)`); err != nil {
		return err
	}
	var prev string
	err := tx.QueryRow(ctx, `SELECT hash FROM audit_log ORDER BY seq DESC LIMIT 1`).Scan(&prev)
	if isNoRows(err) {
		prev = genesisHash
	} else if err != nil {
		return err
	}
	rawData, _ := json.Marshal(in.Data)
	data, err := canonicalJSON(rawData)
	if err != nil {
		return err
	}
	id := newID()
	now := a.Clock.Now()
	var label string
	if in.ActorID != "" {
		_ = tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id=$1`, in.ActorID).Scan(&label)
	}
	if label == "" {
		label = "System"
	}
	row := canonicalRow{ID: id, TS: tsString(now), ActorID: in.ActorID, ActorRole: in.ActorRole, OnBehalfOf: in.OnBehalfOfID,
		Action: in.Action, EntityType: in.EntityType, EntityID: in.EntityID, RequestID: in.RequestID, Summary: in.Summary, Data: data}
	ver := a.chainVersion()
	var h string
	if ver == chainHMAC {
		h, err = chainMAC(a.auditKey(), prev, row)
	} else {
		h, err = chainHash(prev, row)
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO audit_log (id, ts, actor_id, actor_role, on_behalf_of, action, entity_type, entity_id, request_id, data, trace_id, prev_hash, hash, summary, actor_label, chain_version)
VALUES ($1,$2,NULLIF($3,'')::uuid,NULLIF($4,''),NULLIF($5,'')::uuid,$6,$7,NULLIF($8,'')::uuid,NULLIF($9,'')::uuid,$10::jsonb,NULL,$11,$12,$13,$14,$15)`,
		id, now.UTC().Truncate(time.Microsecond), in.ActorID, in.ActorRole, in.OnBehalfOfID, in.Action, in.EntityType, in.EntityID, in.RequestID, string(data), prev, h, in.Summary, label, ver)
	return err
}

type Verification struct {
	OK          bool   `json:"ok"`
	Checked     int64  `json:"checked"`
	FirstBadSeq *int64 `json:"first_bad_seq"`
	HeadHash    string `json:"head_hash"`
	HeadSeq     int64  `json:"head_seq"`
	// ChainVersion is the version of the newest row: 1 unkeyed, 2 keyed (HMAC).
	ChainVersion int `json:"chain_version"`
	// KeyedFromSeq is the first sequence number that must be keyed (set outside the database); AnchorsChecked counts the
	// anchors from the external file the chain was compared against.
	KeyedFromSeq   int64  `json:"keyed_from_seq"`
	AnchorsChecked int    `json:"anchors_checked"`
	Message        string `json:"message,omitempty"`
}

// VerifyAudit recomputes the whole chain from the first row.
func (a *App) VerifyAudit(ctx context.Context) (Verification, error) {
	rows, err := a.Q(ctx).Query(ctx, `
SELECT seq, id::text, ts, COALESCE(actor_id::text,''), COALESCE(actor_role,''), COALESCE(on_behalf_of::text,''), action, entity_type,
       COALESCE(entity_id::text,''), COALESCE(request_id::text,''), summary, data::text, prev_hash, hash, chain_version
FROM audit_log ORDER BY seq`)
	if err != nil {
		return Verification{}, err
	}
	defer rows.Close()
	v := Verification{OK: true, HeadHash: genesisHash}
	anchors, aerr := a.readAnchors()
	if aerr != nil {
		return a.bad(v, 0, "the anchor file cannot be trusted: "+aerr.Error()), nil
	}
	cutover, cerr := a.keyedFrom(anchors)
	if cerr != nil {
		return a.bad(v, 0, cerr.Error()), nil
	}
	keyed := a.Cfg.AuditHMACKey != ""
	if keyed {
		v.KeyedFromSeq = cutover
	}
	anchored := map[int64]string{}
	for _, an := range anchors {
		if keyed {
			anchored[an.Seq] = an.HeadHash
		}
	}
	prev := genesisHash
	lastVer := chainLegacy
	for rows.Next() {
		var seq int64
		var ts time.Time
		var r canonicalRow
		var data, prevHash, hash string
		var ver int
		if err := rows.Scan(&seq, &r.ID, &ts, &r.ActorID, &r.ActorRole, &r.OnBehalfOf, &r.Action, &r.EntityType, &r.EntityID, &r.RequestID, &r.Summary, &data, &prevHash, &hash, &ver); err != nil {
			return v, err
		}
		v.Checked++
		cj, err := canonicalJSON([]byte(data))
		if err != nil {
			return a.bad(v, seq, "unreadable data"), nil
		}
		r.TS = tsString(ts)
		r.Data = cj
		var want string
		switch ver {
		case chainLegacy:
			want, err = chainHash(prev, r)
		case chainHMAC:
			if a.Cfg.AuditHMACKey == "" {
				return a.bad(v, seq, "entries are keyed but AUDIT_HMAC_KEY is not set"), nil
			}
			want, err = chainMAC(a.auditKey(), prev, r)
		default:
			return a.bad(v, seq, fmt.Sprintf("entry %d has an unknown chain version", seq)), nil
		}
		switch {
		case err != nil:
			return v, err
		case keyed && ver == chainLegacy && seq >= cutover:
			// Someone with the owner login can rewrite every row as the old unkeyed chain; the cutover is held outside the database.
			return a.bad(v, seq, fmt.Sprintf("entry %d is unkeyed but every entry from %d on must be keyed", seq, cutover)), nil
		case ver < lastVer:
			return a.bad(v, seq, fmt.Sprintf("entry %d goes back to an older chain version", seq)), nil
		case prevHash != prev:
			return a.bad(v, seq, fmt.Sprintf("entry %d does not follow the one before it", seq)), nil
		case want != hash:
			return a.bad(v, seq, fmt.Sprintf("entry %d was altered after it was written", seq)), nil
		}
		if want, ok := anchored[seq]; ok {
			if hash != want {
				return a.bad(v, seq, fmt.Sprintf("entry %d does not match the anchor published for it", seq)), nil
			}
			delete(anchored, seq)
			v.AnchorsChecked++
		}
		prev = hash
		lastVer = ver
		v.HeadHash, v.HeadSeq, v.ChainVersion = hash, seq, ver
	}
	if err := rows.Err(); err != nil {
		return v, err
	}
	if len(anchored) > 0 { // an anchored entry that is no longer in the log: rows were removed
		first := int64(-1)
		for seq := range anchored {
			if first < 0 || seq < first {
				first = seq
			}
		}
		return a.bad(v, first, fmt.Sprintf("entry %d was anchored but is no longer in the log", first)), nil
	}
	return v, nil
}

func (a *App) bad(v Verification, seq int64, msg string) Verification {
	v.OK = false
	v.FirstBadSeq = &seq
	v.Message = msg
	return v
}
