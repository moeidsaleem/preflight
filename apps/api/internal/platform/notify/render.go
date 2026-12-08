package notify

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
)

// Fact is one label/value row in the details table. Figures render in the mono stack.
type Fact struct {
	Label string
	Value string
	Mono  bool
}

// Message is the content-neutral notification: rendered to HTML + text for email, to an Adaptive Card for Teams.
type Message struct {
	Subject   string
	Preheader string
	Heading   string
	Lines     []string
	Facts     []Fact
	CTALabel  string
	CTAURL    string
	Footer    string
	Badge     string // short step label, e.g. "Step 2 of 3 · IT"
	Reason    string // quoted reason (rejections, changes)
}

// Brand tokens, from packages/tokens/tokens.css (light theme: email clients do not do dark mode reliably).
const (
	cBg      = "#f4f0ea"
	cSurface = "#ffffff"
	cText    = "#2c2d32"
	cText2   = "#524b44"
	cMuted   = "#6f675f"
	cHeading = "#4a4643"
	cLine    = "#d3cfcb"
	cAccent  = "#2d5167"
	cWash    = "#e6edf2"
)

const sansStack = `Switzer, 'Helvetica Neue', Helvetica, Arial, sans-serif`
const monoStack = `'DM Mono', ui-monospace, 'SF Mono', Menlo, Consolas, monospace`

var htmlTpl = template.Must(template.New("mail").Funcs(template.FuncMap{
	"sans": func() template.CSS { return template.CSS(sansStack) },
	"mono": func() template.CSS { return template.CSS(monoStack) },
}).Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="color-scheme" content="light"><title>{{.Subject}}</title></head>
<body style="margin:0;padding:0;background:` + cBg + `;color:` + cText + `;font-family:{{sans}};-webkit-text-size-adjust:100%">
<span style="display:none;max-height:0;overflow:hidden;opacity:0;color:transparent">{{.Preheader}}</span>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:` + cBg + `"><tr><td align="center" style="padding:28px 16px">
<table role="presentation" width="560" cellpadding="0" cellspacing="0" style="width:100%;max-width:560px">
<tr><td style="padding:0 0 16px 0">
  <table role="presentation" cellpadding="0" cellspacing="0"><tr>
    <td style="width:22px;height:22px;background:` + cAccent + `;border-radius:3px;color:#ffffff;font-family:{{mono}};font-size:12px;line-height:22px;text-align:center" aria-hidden="true">P</td>
    <td style="padding-left:10px;font-family:{{sans}};font-size:15px;font-weight:600;letter-spacing:-0.02em;color:` + cHeading + `">Preflight</td>
    {{if .Badge}}<td style="padding-left:12px;font-family:{{mono}};font-size:11px;color:` + cMuted + `;letter-spacing:0.02em">{{.Badge}}</td>{{end}}
  </tr></table>
</td></tr>
<tr><td style="background:` + cSurface + `;border:1px solid ` + cLine + `;border-radius:6px;padding:28px 28px 24px 28px">
  <h1 style="margin:0 0 14px 0;font-family:{{sans}};font-size:22px;line-height:28px;font-weight:500;letter-spacing:-0.02em;color:` + cHeading + `">{{.Heading}}</h1>
  {{range .Lines}}<p style="margin:0 0 12px 0;font-size:15px;line-height:22px;color:` + cText + `">{{.}}</p>{{end}}
  {{if .Reason}}<p style="margin:4px 0 16px 0;padding:10px 14px;border-left:2px solid ` + cAccent + `;background:` + cWash + `;font-size:14px;line-height:21px;color:` + cText2 + `">{{.Reason}}</p>{{end}}
  {{if .Facts}}<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin:8px 0 20px 0;border-top:1px solid ` + cLine + `">
  {{range .Facts}}<tr>
    <td style="padding:9px 12px 9px 0;border-bottom:1px solid ` + cLine + `;font-size:12px;color:` + cMuted + `;width:34%;vertical-align:top">{{.Label}}</td>
    <td style="padding:9px 0;border-bottom:1px solid ` + cLine + `;font-size:14px;color:` + cText + `;{{if .Mono}}font-family:{{mono}};{{end}}">{{.Value}}</td>
  </tr>{{end}}</table>{{end}}
  {{if .CTAURL}}<table role="presentation" cellpadding="0" cellspacing="0" style="margin:6px 0 4px 0"><tr><td style="background:` + cAccent + `;border-radius:3px">
    <a href="{{.CTAURL}}" style="display:inline-block;padding:12px 22px;font-family:{{sans}};font-size:14px;font-weight:500;color:#ffffff;text-decoration:none">{{.CTALabel}}</a>
  </td></tr></table>
  <p style="margin:10px 0 0 0;font-size:12px;line-height:18px;color:` + cMuted + `">If the button does not work, copy this link into your browser:<br><span style="font-family:{{mono}};word-break:break-all">{{.CTAURL}}</span></p>{{end}}
</td></tr>
<tr><td style="padding:16px 4px 0 4px;font-size:12px;line-height:18px;color:` + cMuted + `">{{.Footer}}</td></tr>
</table></td></tr></table></body></html>`))

// RenderHTML renders the branded HTML body.
func RenderHTML(m Message) (string, error) {
	var b bytes.Buffer
	if err := htmlTpl.Execute(&b, m); err != nil {
		return "", err
	}
	return b.String(), nil
}

// RenderText renders the plain-text alternative.
func RenderText(m Message) string {
	var b strings.Builder
	b.WriteString(m.Heading + "\n\n")
	for _, l := range m.Lines {
		b.WriteString(l + "\n\n")
	}
	if m.Reason != "" {
		b.WriteString("Reason: " + m.Reason + "\n\n")
	}
	for _, f := range m.Facts {
		fmt.Fprintf(&b, "%-16s %s\n", f.Label+":", f.Value)
	}
	if len(m.Facts) > 0 {
		b.WriteString("\n")
	}
	if m.CTAURL != "" {
		b.WriteString(m.CTALabel + ": " + m.CTAURL + "\n\n")
	}
	b.WriteString("--\n" + m.Footer + "\n")
	return b.String()
}

// AdaptiveCard builds the Teams incoming-webhook payload (message with an Adaptive Card 1.4 attachment).
func AdaptiveCard(m Message) map[string]any {
	body := []any{
		map[string]any{"type": "TextBlock", "text": m.Heading, "weight": "Bolder", "size": "Medium", "wrap": true},
	}
	if m.Badge != "" {
		body = append(body, map[string]any{"type": "TextBlock", "text": m.Badge, "isSubtle": true, "spacing": "None", "wrap": true})
	}
	for _, l := range m.Lines {
		body = append(body, map[string]any{"type": "TextBlock", "text": l, "wrap": true})
	}
	if m.Reason != "" {
		body = append(body, map[string]any{"type": "Container", "style": "emphasis", "items": []any{
			map[string]any{"type": "TextBlock", "text": m.Reason, "wrap": true}}})
	}
	if len(m.Facts) > 0 {
		facts := make([]any, 0, len(m.Facts))
		for _, f := range m.Facts {
			facts = append(facts, map[string]any{"title": f.Label, "value": f.Value})
		}
		body = append(body, map[string]any{"type": "FactSet", "facts": facts})
	}
	card := map[string]any{
		"type": "AdaptiveCard", "$schema": "http://adaptivecards.io/schemas/adaptive-card.json", "version": "1.4",
		"msteams": map[string]any{"width": "Full"},
		"body":    body,
	}
	if m.CTAURL != "" {
		// OpenUrl only: the card opens the confirmation screen, it never decides anything itself.
		card["actions"] = []any{map[string]any{"type": "Action.OpenUrl", "title": m.CTALabel, "url": m.CTAURL}}
	}
	return map[string]any{
		"type": "message",
		"attachments": []any{map[string]any{
			"contentType": "application/vnd.microsoft.card.adaptive", "contentUrl": nil, "content": card,
		}},
	}
}
