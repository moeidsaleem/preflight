package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/moeidsaleem/preflight/apps/api/internal/ai"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/workflow"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
)

const MaxUploadBytes = 10 << 20

var poRef = regexp.MustCompile(`\bPO-[A-Z0-9]+(?:-[A-Z0-9]+)*\b`)

// sniff decides the content type from the bytes, never from what the browser said.
func sniff(data []byte) (ct, ext string, ok bool) {
	switch {
	case bytes.HasPrefix(data, []byte("%PDF-")):
		return "application/pdf", ".pdf", true
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", ".png", true
	case len(data) > 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "image/jpeg", ".jpg", true
	case len(data) > 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp", ".webp", true
	}
	return "", "", false
}

type extractCache struct {
	mu sync.Mutex
	m  map[string]json.RawMessage
	q  []string
}

var xcache = &extractCache{m: map[string]json.RawMessage{}}

func (c *extractCache) get(k string) (json.RawMessage, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[k]
	return v, ok
}

func (c *extractCache) put(k string, v json.RawMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.m[k]; !ok {
		c.q = append(c.q, k)
		if len(c.q) > 64 {
			delete(c.m, c.q[0])
			c.q = c.q[1:]
		}
	}
	c.m[k] = v
}

// extract runs the reader once per distinct file. It returns the JSON stored on the attachment and its status.
// The only error it returns is the 429 of a daily cap (aicaps.go); every other failure is the status "failed".
func (a *App) extract(ctx context.Context, actor User, data []byte, ct, filename string) (json.RawMessage, string, *ai.Extraction, error) {
	if a.AI == nil || !a.AI.Enabled() {
		return nil, "disabled", nil, nil
	}
	sum := sha256.Sum256(data)
	key := hex.EncodeToString(sum[:])
	if cached, ok := xcache.get(key); ok { // this very file was read moments ago (the wizard prefill): no second call, no second count
		var ex ai.Extraction
		if json.Unmarshal(cached, &ex) == nil {
			return cached, "done", &ex, nil
		}
	}
	if err := a.reserveAIRead(ctx, actor, key); err != nil {
		return nil, "", nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	ex, err := a.AI.Extract(cctx, data, ct, filename)
	if err != nil || ex == nil {
		return nil, "failed", nil, nil
	}
	raw, err := json.Marshal(ex)
	if err != nil {
		return nil, "failed", nil, nil
	}
	xcache.put(key, raw)
	return raw, "done", ex, nil
}

// ExtractOnly reads a file for the wizard prefill without keeping it. Returns ai.ErrDisabled when the feature is off.
func (a *App) ExtractOnly(ctx context.Context, actor User, filename string, data []byte) (json.RawMessage, error) {
	ct, _, ok := sniff(data)
	if !ok {
		return nil, problem(http.StatusUnsupportedMediaType, "unsupported_file", "Unsupported file", "Upload a PDF or an image (PNG, JPEG, WebP).")
	}
	if a.AI == nil || !a.AI.Enabled() {
		return nil, problem(http.StatusServiceUnavailable, "ai_disabled", "Reading is switched off", "Reading quotes needs an API key. Enter the details by hand.")
	}
	raw, status, _, err := a.extract(ctx, actor, data, ct, filename)
	if err != nil {
		return nil, err
	}
	if status != "done" {
		return nil, problem(http.StatusBadGateway, "extraction_failed", "Could not read that file", "Enter the details by hand.")
	}
	return raw, nil
}

func (a *App) storeFile(id, ext string, data []byte) (string, error) {
	dir := filepath.Join(a.Cfg.StorageDir, a.Clock.Now().Format("2006"))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	key := filepath.Join(a.Clock.Now().Format("2006"), id+ext)
	return key, os.WriteFile(filepath.Join(a.Cfg.StorageDir, key), data, 0o640)
}

func safeName(s string) string {
	s = filepath.Base(strings.ReplaceAll(s, "\\", "/"))
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == '"' || r == 127 {
			return -1
		}
		return r
	}, s)
	if s == "" || s == "." {
		return "file"
	}
	if len(s) > 120 {
		s = s[len(s)-120:]
	}
	return s
}

func (a *App) attachmentDTO(ctx context.Context, id string) (Attachment, error) {
	var at Attachment
	var rid *string
	var ex []byte
	err := a.Q(ctx).QueryRow(ctx, `SELECT id::text, request_id::text, kind, filename, content_type, size_bytes, sha256, extraction_status, extraction, created_at FROM attachments WHERE id=$1`, id).
		Scan(&at.ID, &rid, &at.Kind, &at.Filename, &at.ContentType, &at.SizeBytes, &at.SHA256, &at.ExtractionStatus, &ex, &at.CreatedAt)
	if isNoRows(err) {
		return at, NotFound("file")
	}
	at.RequestID = rid
	if len(ex) > 0 {
		at.Extraction = json.RawMessage(ex)
	}
	return at, err
}

// SaveAttachment stores a quote, invoice or other file against a request and reads it when the AI is on.
func (a *App) SaveAttachment(ctx context.Context, actor User, requestID, kind, filename string, data []byte) (Attachment, error) {
	if kind != "quote" && kind != "invoice" && kind != "other" {
		return Attachment{}, Invalid("Say whether this is a quote, an invoice or another file", FieldError{"kind", "Choose quote, invoice or other"})
	}
	if len(data) == 0 {
		return Attachment{}, Invalid("That file is empty")
	}
	if len(data) > MaxUploadBytes {
		return Attachment{}, problem(http.StatusRequestEntityTooLarge, "file_too_large", "File too large", "Files can be up to 10 MB.")
	}
	ct, ext, ok := sniff(data)
	if !ok {
		return Attachment{}, problem(http.StatusUnsupportedMediaType, "unsupported_file", "Unsupported file", "Upload a PDF or an image (PNG, JPEG, WebP).")
	}
	r, err := a.loadRequestRow(ctx, requestID)
	if err != nil {
		return Attachment{}, err
	}
	allowed := r.actsFor(actor.ID) || (actor.Has("finance") && kind == "invoice")
	if !allowed {
		if vis, _ := a.canViewRequest(ctx, actor, requestID); !vis {
			return Attachment{}, NotFound("request")
		}
		return Attachment{}, Forbidden("Only the requester can attach files to this request")
	}
	switch r.Status {
	case "rejected", "withdrawn", "cancelled", "closed":
		return Attachment{}, Conflict("illegal_transition", "This request is finished; start a new one to attach files")
	}
	// Reading is a convenience here, storing the file is the job: at a daily cap the file is kept unread (status failed)
	// instead of refusing the upload, so a request is never blocked from submission by the AI cap.
	raw, status, _, err := a.extract(ctx, actor, data, ct, filename)
	if isAICap(err) {
		raw, status, err = nil, "failed", nil
	}
	if err != nil {
		return Attachment{}, err
	}
	id := newID()
	sum := sha256.Sum256(data)
	key, err := a.storeFile(id, ext, data)
	if err != nil {
		return Attachment{}, err
	}
	err = a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO attachments (id, request_id, kind, filename, content_type, size_bytes, sha256, storage_key, extraction, extraction_status, uploaded_by, created_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,$11,$12)`, id, requestID, kind, safeName(filename), ct, len(data), hex.EncodeToString(sum[:]), key, nullJSON(raw), status, actor.ID, a.Clock.Now()); err != nil {
			return err
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "attachment.added", EntityType: "attachment", EntityID: id, RequestID: requestID,
			Summary: fmt.Sprintf("%s attached a %s to %s", actor.Name, kind, r.Number), Data: map[string]any{"kind": kind, "filename": safeName(filename), "size_bytes": len(data), "sha256": hex.EncodeToString(sum[:]), "extraction": status}})
	})
	if err != nil {
		return Attachment{}, err
	}
	return a.attachmentDTO(ctx, id)
}

func nullJSON(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	return string(b)
}

// AttachmentFile returns the bytes if the viewer may see the request (or, for an unmatched invoice, Finance).
func (a *App) AttachmentFile(ctx context.Context, viewer User, id string) (name, ct string, data []byte, err error) {
	if !validUUID(id) {
		return "", "", nil, NotFound("file")
	}
	var rid *string
	var key string
	var kind string
	err = a.Q(ctx).QueryRow(ctx, `SELECT request_id::text, filename, content_type, storage_key, kind FROM attachments WHERE id=$1`, id).Scan(&rid, &name, &ct, &key, &kind)
	if isNoRows(err) {
		return "", "", nil, NotFound("file")
	}
	if err != nil {
		return
	}
	if rid != nil {
		if ok, e := a.canViewRequest(ctx, viewer, *rid); e != nil || !ok {
			return "", "", nil, NotFound("file")
		}
		if err = a.auditCoverReads(ctx, viewer, "attachment", *rid); err != nil {
			return "", "", nil, err
		}
	} else if !viewer.Has("finance") {
		return "", "", nil, NotFound("file")
	}
	data, err = os.ReadFile(filepath.Join(a.Cfg.StorageDir, filepath.Clean(key)))
	return
}

func (a *App) GetAttachment(ctx context.Context, viewer User, id string) (Attachment, error) {
	at, err := a.attachmentDTO(ctx, id)
	if err != nil {
		return at, err
	}
	if at.RequestID != nil {
		if ok, e := a.canViewRequest(ctx, viewer, *at.RequestID); e != nil || !ok {
			return Attachment{}, NotFound("file")
		}
		if err := a.auditCoverReads(ctx, viewer, "attachment", *at.RequestID); err != nil {
			return Attachment{}, err
		}
	} else if !viewer.Has("finance") {
		return Attachment{}, NotFound("file")
	}
	return at, nil
}

func (a *App) AddComment(ctx context.Context, actor User, requestID, body string) (Comment, error) {
	body = trimmed(body)
	if body == "" || len([]rune(body)) > 4000 {
		return Comment{}, Invalid("Write a comment of up to 4,000 characters", FieldError{"body", "Write a comment of up to 4,000 characters"})
	}
	ok, err := a.canViewRequest(ctx, actor, requestID)
	if err != nil {
		return Comment{}, err
	}
	if !ok {
		return Comment{}, NotFound("request")
	}
	id := newID()
	var number string
	err = a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT number FROM requests WHERE id=$1`, requestID).Scan(&number); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO comments (id, request_id, author_id, body, created_at) VALUES ($1,$2,$3,$4,$5)`, id, requestID, actor.ID, body, a.Clock.Now()); err != nil {
			return err
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "comment.added", EntityType: "comment", EntityID: id, RequestID: requestID,
			Summary: fmt.Sprintf("%s commented on %s", actor.Name, number), Data: map[string]any{"length": len([]rune(body))}})
	})
	if err != nil {
		return Comment{}, err
	}
	return Comment{ID: id, Author: UserRef{ID: actor.ID, DisplayName: actor.Name, Title: actor.Title}, Body: body, CreatedAt: a.Clock.Now()}, nil
}

// ----- invoices and matching -----

type InvoiceUpload struct {
	Attachment Attachment     `json:"attachment"`
	Matches    []InvoiceMatch `json:"matches"`
}

// OpenForInvoice implements ai.RequestReader: approved requests that have no invoice yet.
func (a *App) OpenForInvoice(ctx context.Context) ([]ai.Candidate, error) {
	rows, err := a.Q(ctx).Query(ctx, `
SELECT f.id::text, f.number, f.title, f.vendor, rv.description, rv.amount_minor, rv.currency, rv.amount_is_per_month, rv.term_months, COALESCE(f.approved_at, f.created_at), f.recurring, COALESCE(p.name,''), COALESCE(p.code,'')
FROM request_facts f JOIN request_revisions rv ON rv.id=f.rev_id LEFT JOIN projects p ON p.id=f.project_id
WHERE f.status IN ('approved','revision_pending') ORDER BY f.approved_at DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ai.Candidate{}
	for rows.Next() {
		var c ai.Candidate
		var amt int64
		var cur, desc string
		var per bool
		var term int
		var at time.Time
		if err := rows.Scan(&c.RequestID, &c.Number, &c.Title, &c.Vendor, &desc, &amt, &cur, &per, &term, &at, &c.Recurring, &c.Project, &c.ProjectKey); err != nil {
			return nil, err
		}
		if per && term > 1 {
			amt *= int64(term)
		}
		c.Total = ai.Money{AmountMinor: amt, Currency: cur}
		c.ApprovedAt = at.UTC().Format("2006-01-02")
		c.PORef = c.Number
		if m := poRef.FindString(c.Title + " " + desc); m != "" {
			c.PORef = m // an invoice that quotes the supplier's PO number matches on it
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// UploadInvoice (Finance): stores the invoice, reads it, and suggests which approved requests it belongs to. It only proposes.
func (a *App) UploadInvoice(ctx context.Context, actor User, filename string, data []byte) (InvoiceUpload, error) {
	if err := a.requireFinance(actor); err != nil {
		return InvoiceUpload{}, err
	}
	if len(data) == 0 || len(data) > MaxUploadBytes {
		return InvoiceUpload{}, problem(http.StatusRequestEntityTooLarge, "file_too_large", "File too large", "Files can be up to 10 MB.")
	}
	ct, ext, ok := sniff(data)
	if !ok {
		return InvoiceUpload{}, problem(http.StatusUnsupportedMediaType, "unsupported_file", "Unsupported file", "Upload a PDF or an image (PNG, JPEG, WebP).")
	}
	raw, status, ex, err := a.extract(ctx, actor, data, ct, filename) // before the file is stored: a refused read leaves nothing behind
	if err != nil {
		return InvoiceUpload{}, err
	}
	id := newID()
	sum := sha256.Sum256(data)
	key, err := a.storeFile(id, ext, data)
	if err != nil {
		return InvoiceUpload{}, err
	}
	var matches []ai.Match
	if ex != nil {
		cands, err := a.OpenForInvoice(ctx)
		if err != nil {
			return InvoiceUpload{}, err
		}
		matches, _ = a.AI.SuggestMatches(ctx, ex, cands)
	}
	err = a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO attachments (id, request_id, kind, filename, content_type, size_bytes, sha256, storage_key, extraction, extraction_status, uploaded_by, created_at)
VALUES ($1,NULL,'invoice',$2,$3,$4,$5,$6,$7::jsonb,$8,$9,$10)`, id, safeName(filename), ct, len(data), hex.EncodeToString(sum[:]), key, nullJSON(raw), status, actor.ID, a.Clock.Now()); err != nil {
			return err
		}
		for i, m := range matches {
			if i >= 5 {
				break
			}
			reasons, _ := json.Marshal(m.Reasons)
			if _, err := tx.Exec(ctx, `INSERT INTO invoice_matches (attachment_id, request_id, score, reasons) VALUES ($1,$2,$3,$4::jsonb) ON CONFLICT (attachment_id, request_id) DO UPDATE SET score=EXCLUDED.score, reasons=EXCLUDED.reasons`,
				id, m.RequestID, m.Score, string(reasons)); err != nil {
				return err
			}
		}
		return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "invoice.uploaded", EntityType: "attachment", EntityID: id,
			Summary: fmt.Sprintf("%s uploaded an invoice (%s)", actor.Name, safeName(filename)), Data: map[string]any{"matches": len(matches), "extraction": status, "sha256": hex.EncodeToString(sum[:])}})
	})
	if err != nil {
		return InvoiceUpload{}, err
	}
	at, err := a.attachmentDTO(ctx, id)
	if err != nil {
		return InvoiceUpload{}, err
	}
	up := InvoiceUpload{Attachment: at, Matches: []InvoiceMatch{}}
	rows, err := a.Q(ctx).Query(ctx, `SELECT m.attachment_id::text, m.request_id::text, r.number, f.title, m.score::float8, m.reasons, m.status
FROM invoice_matches m JOIN requests r ON r.id=m.request_id JOIN request_facts f ON f.id=m.request_id WHERE m.attachment_id=$1 ORDER BY m.score DESC`, id)
	if err != nil {
		return up, err
	}
	defer rows.Close()
	for rows.Next() {
		var m InvoiceMatch
		var reasons []byte
		if err := rows.Scan(&m.AttachmentID, &m.RequestID, &m.RequestNumber, &m.Title, &m.Score, &reasons, &m.Status); err != nil {
			return up, err
		}
		_ = json.Unmarshal(reasons, &m.Reasons)
		if m.Reasons == nil {
			m.Reasons = []string{}
		}
		up.Matches = append(up.Matches, m)
	}
	return up, rows.Err()
}

// DecideInvoiceMatch is the human step: confirm records the invoice against the request (approved to invoiced).
func (a *App) DecideInvoiceMatch(ctx context.Context, actor User, attachmentID, requestID, decision string) (RequestDetail, error) {
	if err := a.requireFinance(actor); err != nil {
		return RequestDetail{}, err
	}
	if decision != "confirm" && decision != "reject" {
		return RequestDetail{}, Invalid("Choose confirm or reject")
	}
	err := a.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		r, err := a.lockRequest(ctx, requestID)
		if err != nil {
			return err
		}
		at, err := a.attachmentDTO(ctx, attachmentID)
		if err != nil {
			return err
		}
		var score float64
		if err := tx.QueryRow(ctx, `SELECT score::float8 FROM invoice_matches WHERE attachment_id=$1 AND request_id=$2`, attachmentID, requestID).Scan(&score); err != nil {
			return NotFound("match")
		}
		status := "rejected"
		if decision == "confirm" {
			status = "confirmed"
		}
		if _, err := tx.Exec(ctx, `UPDATE invoice_matches SET status=$3, decided_by=$4 WHERE attachment_id=$1 AND request_id=$2`, attachmentID, requestID, status, actor.ID); err != nil {
			return err
		}
		if decision == "reject" {
			return a.Audit(ctx, tx, AuditInput{ActorID: actor.ID, ActorRole: primaryRole(actor), Action: "invoice.match_rejected", EntityType: "attachment", EntityID: attachmentID, RequestID: requestID,
				Summary: fmt.Sprintf("%s rejected the suggested match of an invoice to %s", actor.Name, r.Number), Data: map[string]any{"score": score}})
		}
		if r.Status != string(workflow.Approved) {
			return Conflict("illegal_transition", "Only an approved request that has no invoice yet can take this invoice")
		}
		in := InvoiceInput{InvoiceRef: at.Filename, AttachmentID: &attachmentID}
		if len(at.Extraction) > 0 {
			var ex struct {
				Fields struct {
					Invoice *struct{ Value string }      `json:"invoice_number"`
					Amount  *struct{ Value money.Money } `json:"amount"`
				} `json:"fields"`
			}
			if json.Unmarshal(at.Extraction, &ex) == nil {
				if ex.Fields.Invoice != nil && trimmed(ex.Fields.Invoice.Value) != "" {
					in.InvoiceRef = trimmed(ex.Fields.Invoice.Value)
				}
				if ex.Fields.Amount != nil && ex.Fields.Amount.Value.Amount > 0 {
					m := ex.Fields.Amount.Value
					in.Amount = &m
				}
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE attachments SET request_id=$2 WHERE id=$1`, attachmentID, requestID); err != nil {
			return err
		}
		if err := a.recordInvoiceTx(ctx, tx, actor, r, in); err != nil {
			return err
		}
		rev, err := a.loadRevision(ctx, r.ApprovedRev)
		if err != nil {
			return err
		}
		pv := 0
		if r.PolicyVersion != nil {
			pv = *r.PolicyVersion
		}
		return a.emit(ctx, tx, cloudevent.InvoiceMatched, requestID, struct {
			cloudevent.RequestRef
			AttachmentID string  `json:"attachment_id"`
			Score        float64 `json:"score"`
		}{a.requestRef(r, rev, actor.ID, "", pv), attachmentID, score})
	})
	if err != nil {
		var p *Problem
		if errors.As(err, &p) {
			return RequestDetail{}, err
		}
		return RequestDetail{}, err
	}
	return a.GetRequest(ctx, actor, requestID)
}
