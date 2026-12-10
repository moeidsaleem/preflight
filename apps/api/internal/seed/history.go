package seed

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/moeidsaleem/preflight/apps/api/internal/app"
	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
)

// History plays about sixty requests through the real commands on a fake clock, oldest action first, so the audit chain,
// outbox and every timestamp are what the API would have produced. It ends on the real present.
type History struct {
	App  *app.App
	Clk  *clock.Fake
	Ctx  context.Context
	IDs  map[string]string
	Cats map[string]string
	Proj map[string]string
	Now  time.Time

	acts []action
	n    int
	Log  func(string, ...any)
}

type action struct {
	at  time.Time
	seq int
	fn  func() error
}

func (h *History) add(at time.Time, fn func() error) {
	h.n++
	h.acts = append(h.acts, action{at, h.n, fn})
}

// Run executes the timeline in time order.
func (h *History) Run() error {
	sort.SliceStable(h.acts, func(i, j int) bool {
		if h.acts[i].at.Equal(h.acts[j].at) {
			return h.acts[i].seq < h.acts[j].seq
		}
		return h.acts[i].at.Before(h.acts[j].at)
	})
	for i, a := range h.acts {
		h.Clk.Set(a.at)
		if err := a.fn(); err != nil {
			return fmt.Errorf("history action %d at %s: %w", i, a.at.Format(time.RFC3339), err)
		}
	}
	h.Clk.Set(h.Now)
	return nil
}

func (h *History) user(handle string) app.User {
	u, err := h.App.UserByID(h.Ctx, h.IDs[handle])
	if err != nil {
		panic(fmt.Sprintf("seed: unknown person %q: %v", handle, err))
	}
	return u
}

// local converts a USD figure to the currency at the seed rates, rounded to a tidy figure.
func (h *History) local(usd float64, cur string) money.Money {
	if cur == "USD" {
		return money.Money{Amount: int64(math.Round(usd * 100)), Currency: "USD"}
	}
	r, _ := new(float64), 0
	_ = r
	var rate float64
	_, _ = fmt.Sscanf(FX[cur], "%g", &rate)
	units := usd / rate
	round := math.Pow(10, math.Floor(math.Log10(units))-2)
	units = math.Round(units/round) * round
	return money.Money{Amount: int64(units * math.Pow(10, float64(money.Exponent(cur)))), Currency: cur}
}

// units is an exact amount in a currency (not converted from dollars).
func (h *History) units(v float64, cur string) money.Money {
	return money.Money{Amount: int64(math.Round(v * math.Pow(10, float64(money.Exponent(cur))))), Currency: cur}
}

type Case struct {
	h   *History
	t   time.Time
	who string
	d   app.RequestDetail
}

func (h *History) Case(who string, daysAgo float64) *Case {
	return &Case{h: h, who: who, t: h.Now.Add(-time.Duration(daysAgo * 24 * float64(time.Hour)))}
}

// After moves this case's clock forward.
func (c *Case) After(hours float64) *Case {
	c.t = c.t.Add(time.Duration(hours * float64(time.Hour)))
	return c
}

func (c *Case) run(fn func() error) *Case {
	c.h.add(c.t, fn)
	return c
}

type Mod func(*app.RequestInput)

func (c *Case) Draft(cat string, amt money.Money, title string, mods ...Mod) *Case {
	return c.run(func() error {
		reason := "Supplier issues none for this"
		in := app.RequestInput{Title: title, CategoryID: c.h.Cats[cat], Amount: amt, TermMonths: 1, NoQuoteReason: &reason}
		for _, m := range mods {
			m(&in)
		}
		d, err := c.h.App.CreateRequest(c.h.Ctx, c.h.user(c.who), in)
		c.d = d
		return err
	})
}

func (c *Case) Submit() *Case {
	return c.run(func() error {
		d, err := c.h.App.Submit(c.h.Ctx, c.h.user(c.who), c.d.ID, c.d.Version)
		if err == nil {
			c.d = d
		}
		return err
	})
}

func (c *Case) Edit(mod func(*app.RequestInput)) *Case {
	return c.run(func() error {
		cur := c.d
		in := app.RequestInput{Title: cur.Revision.Title, Description: cur.Revision.Description, Vendor: cur.Revision.Vendor, CategoryID: cur.Category.ID, Amount: cur.Revision.Amount,
			AmountIsPerMonth: cur.Revision.AmountIsPerMonth, TermMonths: cur.Revision.TermMonths, Recurring: cur.Recurring, RenewalDate: cur.RenewalDate, Sensitive: cur.Sensitive, NoQuoteReason: cur.Revision.NoQuoteReason}
		if cur.Project != nil {
			in.ProjectID = &cur.Project.ID
		}
		mod(&in)
		d, err := c.h.App.UpdateRequest(c.h.Ctx, c.h.user(c.who), cur.ID, cur.Version, in)
		if err == nil {
			c.d = d
		}
		return err
	})
}

func (c *Case) pendingStep() (app.Step, error) {
	for _, s := range c.d.Steps {
		if s.Status == "pending" && !s.Superseded {
			return s, nil
		}
	}
	return app.Step{}, fmt.Errorf("%s has no pending step (status %s)", c.d.Number, c.d.Status)
}

// Approve acts as the named person. If they are not the approver but cover for them, it is recorded on their behalf.
func (c *Case) Approve(handle string) *Case {
	return c.run(func() error {
		s, err := c.pendingStep()
		if err != nil {
			return err
		}
		d, err := c.h.App.Approve(c.h.Ctx, c.h.user(handle), s.ID, c.d.Version, app.ApproveInput{RevisionHash: c.d.Revision.ContentHash, ConfirmHold: true})
		if err == nil {
			c.d = d
		}
		return err
	})
}

func (c *Case) Reject(handle, reason string) *Case {
	return c.run(func() error {
		s, err := c.pendingStep()
		if err != nil {
			return err
		}
		d, err := c.h.App.Reject(c.h.Ctx, c.h.user(handle), s.ID, c.d.Version, app.RejectInput{Reason: reason})
		if err == nil {
			c.d = d
		}
		return err
	})
}

func (c *Case) SendBack(handle, reason string) *Case {
	return c.run(func() error {
		s, err := c.pendingStep()
		if err != nil {
			return err
		}
		d, err := c.h.App.Reject(c.h.Ctx, c.h.user(handle), s.ID, c.d.Version, app.RejectInput{Reason: reason, RequestChanges: true})
		if err == nil {
			c.d = d
		}
		return err
	})
}

func (c *Case) Open(handle string) *Case {
	return c.run(func() error {
		s, err := c.pendingStep()
		if err != nil {
			return err
		}
		d, err := c.h.App.OpenStep(c.h.Ctx, c.h.user(handle), s.ID)
		if err == nil {
			c.d = d
		}
		return err
	})
}

func (c *Case) Withdraw(reason string) *Case {
	return c.run(func() error {
		d, err := c.h.App.Withdraw(c.h.Ctx, c.h.user(c.who), c.d.ID, c.d.Version, reason)
		if err == nil {
			c.d = d
		}
		return err
	})
}

func (c *Case) Cancel(handle, reason string) *Case {
	return c.run(func() error {
		d, err := c.h.App.Cancel(c.h.Ctx, c.h.user(handle), c.d.ID, c.d.Version, reason)
		if err == nil {
			c.d = d
		}
		return err
	})
}

func (c *Case) Revise(amt money.Money, reason string) *Case {
	return c.run(func() error {
		d, err := c.h.App.Revise(c.h.Ctx, c.h.user(c.who), c.d.ID, c.d.Version, app.RevisionInput{Amount: amt, TermMonths: c.d.Revision.TermMonths, ChangeReason: reason})
		if err == nil {
			c.d = d
		}
		return err
	})
}

// FollowUp raises the new linked request a higher figure needs, and submits it.
func (c *Case) FollowUp(amt money.Money, reason string) *Case {
	return c.run(func() error {
		u := c.h.user(c.who)
		d, err := c.h.App.FollowUp(c.h.Ctx, u, c.d.ID)
		if err != nil {
			return err
		}
		in := app.RequestInput{Title: d.Revision.Title, Description: reason, Vendor: d.Revision.Vendor, CategoryID: d.Category.ID, Amount: amt,
			AmountIsPerMonth: d.Revision.AmountIsPerMonth, TermMonths: d.Revision.TermMonths, Recurring: d.Recurring, NoQuoteReason: &reason}
		if d.Project != nil {
			in.ProjectID = &d.Project.ID
		}
		if d, err = c.h.App.UpdateRequest(c.h.Ctx, u, d.ID, d.Version, in); err != nil {
			return err
		}
		if d, err = c.h.App.Submit(c.h.Ctx, u, d.ID, d.Version); err != nil {
			return err
		}
		c.d = d
		return nil
	})
}

func (c *Case) Invoice(handle, ref string) *Case {
	return c.run(func() error {
		d, err := c.h.App.RecordInvoice(c.h.Ctx, c.h.user(handle), c.d.ID, c.d.Version, app.InvoiceInput{InvoiceRef: ref})
		if err == nil {
			c.d = d
		}
		return err
	})
}

// Pay records payment. paid nil means exactly what was approved.
func (c *Case) Pay(handle, ref string, paid *money.Money) *Case {
	return c.run(func() error {
		amt := c.d.Revision.Amount
		if c.d.Revision.AmountIsPerMonth && c.d.Revision.TermMonths > 1 {
			amt.Amount *= int64(c.d.Revision.TermMonths)
		}
		if c.d.ApprovedRevisionNo != nil {
			for _, r := range c.d.Revisions {
				if r.RevNo == *c.d.ApprovedRevisionNo {
					amt = r.Amount
					if r.AmountIsPerMonth && r.TermMonths > 1 {
						amt.Amount *= int64(r.TermMonths)
					}
				}
			}
		}
		if paid != nil {
			amt = *paid
		}
		d, err := c.h.App.MarkPaid(c.h.Ctx, c.h.user(handle), c.d.ID, c.d.Version, app.PaymentInput{InvoiceRef: ref, PaidAmount: amt})
		if err == nil {
			c.d = d
		}
		return err
	})
}

func (c *Case) Close(handle string) *Case {
	return c.run(func() error {
		d, err := c.h.App.Close(c.h.Ctx, c.h.user(handle), c.d.ID, c.d.Version)
		if err == nil {
			c.d = d
		}
		return err
	})
}

func (c *Case) Comment(handle, text string) *Case {
	return c.run(func() error {
		_, err := c.h.App.AddComment(c.h.Ctx, c.h.user(handle), c.d.ID, text)
		return err
	})
}

// Quote attaches a small generated PDF to the draft before it is submitted.
func (c *Case) Quote(supplier string, amt money.Money) *Case {
	return c.run(func() error {
		data := quotePDF(supplier, amt, c.d.Number)
		at, err := c.h.App.SaveAttachment(app.ContextWithoutAICaps(c.h.Ctx), c.h.user(c.who), c.d.ID, "quote", fmt.Sprintf("quote-%s.pdf", supplier), data)
		if err != nil {
			return err
		}
		return c.h.setQuote(c, at.ID)
	})
}

func (h *History) setQuote(c *Case, attachmentID string) error {
	cur := c.d
	in := app.RequestInput{Title: cur.Revision.Title, Description: cur.Revision.Description, Vendor: cur.Revision.Vendor, CategoryID: cur.Category.ID, Amount: cur.Revision.Amount,
		AmountIsPerMonth: cur.Revision.AmountIsPerMonth, TermMonths: cur.Revision.TermMonths, Recurring: cur.Recurring, RenewalDate: cur.RenewalDate, Sensitive: cur.Sensitive, AfterTheFact: cur.AfterTheFact, AfterTheFactReason: cur.AfterTheFactReason, QuoteAttachmentID: &attachmentID}
	if cur.Project != nil {
		in.ProjectID = &cur.Project.ID
	}
	d, err := h.App.UpdateRequest(h.Ctx, h.user(c.who), cur.ID, cur.Version, in)
	if err == nil {
		c.d = d
	}
	return err
}

func (h *History) delegate(from, to string, daysAgoStart, daysAhead float64) {
	h.add(h.Now.Add(-time.Duration(daysAgoStart*24*float64(time.Hour))), func() error {
		_, err := h.App.CreateDelegation(h.Ctx, h.user(from), app.DelegationInput{DelegateID: h.IDs[to], StartsAt: h.Now.Add(-time.Duration(daysAgoStart * 24 * float64(time.Hour))),
			EndsAt: h.Now.Add(time.Duration(daysAhead * 24 * float64(time.Hour))), Reason: "Travelling: on a flight to Johannesburg and the Kolwezi site"})
		return err
	})
}

// quotePDF writes a small, valid one-page PDF so the demo has real files to open.
func quotePDF(supplier string, amt money.Money, ref string) []byte {
	lines := []string{"QUOTATION", "Supplier: " + supplier, "Reference: " + ref, "Total: " + money.Format(amt), "Valid for 30 days. Payment terms: 30 days from invoice."}
	stream := "BT /F1 14 Tf 60 760 Td 18 TL\n"
	for _, l := range lines {
		stream += "(" + pdfEscape(l) + ") Tj T*\n"
	}
	stream += "ET"
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	out := "%PDF-1.4\n"
	var offs []int
	for i, o := range objs {
		offs = append(offs, len(out))
		out += fmt.Sprintf("%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := len(out)
	out += fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		out += fmt.Sprintf("%010d 00000 n \n", o)
	}
	out += fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, x)
	return []byte(out)
}

func pdfEscape(s string) string {
	r := ""
	for _, c := range s {
		switch c {
		case '(', ')', '\\':
			r += "\\" + string(c)
		default:
			if c < 128 {
				r += string(c)
			}
		}
	}
	return r
}
