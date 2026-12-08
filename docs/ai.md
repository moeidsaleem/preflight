# AI: reading and matching

Preflight uses a Claude model for two jobs: reading a quote or invoice into structured fields, and proposing which approved request an invoice belongs to. The AI only proposes. It never approves, pays, confirms a match or changes a request. A person always takes the action, and that action is audited.

## Modes

| Mode | When | Behaviour |
|---|---|---|
| `claude` | `ANTHROPIC_API_KEY` is set | Live reading with the model in `AI_MODEL` (default `claude-sonnet-5-5`). |
| `demo` | No key and `DEMO_MODE=true` | A deterministic mock returns sample readings. Every result carries `demo: true` and the UI says it is a sample. |
| `off` | No key and not demo | `POST /extract` answers 503. The web app hides prefill and the wizard works by hand. |

The mode is reported by the API so the UI can adapt. Tests use the mock and a fake HTTP server. They never call the real API.

## Reading a document

1. The requester uploads a PDF or image (PNG, JPEG, WebP, GIF) up to 10 MB. The file type is detected from the bytes, not from the name.
2. The server sends the document to the Claude Messages API with a forced tool call. The tool schema is flat, so the model returns plain fields.
3. The reply is validated in Go. Amounts become integer minor units. Dates must be real. Currency must be a known code. Totals are checked against line items.
4. The result is returned with confidence for every field and a short source quote and page for each.

Fields read: kind (quote, invoice, other), supplier, total amount and currency, quote or invoice number, purchase order or project reference, issue date, due date, valid until, term in months, and line items.

## Confidence and flags

Each field has a confidence from 0 to 1. Values below 0.7 are marked for a person to check. The reading also carries flags:

| Flag | Meaning |
|---|---|
| `low_confidence` | A field was hard to read. |
| `unknown_currency` | The currency code is not recognised. |
| `unreadable_amount` | The total could not be read as a number. |
| `total_mismatch` | Line items do not add up to the total. |
| `injection_suspected` | The document contains text that looks like instructions to an AI. |
| `bad_date`, `date_order` | A date is invalid or out of order. |
| `negative_amount` | A negative amount was read. |

`needs_review` is true when the overall confidence or the amount confidence is below 0.7, or when any serious flag is present. The wizard shows the prefill with its confidence, and the requester can edit every value before submitting.

## Matching an invoice to a request

When Finance uploads an invoice, the invoice is read and then scored against approved requests that are not yet paid. The scorer is deterministic code, not the model, so the same input always gives the same ranking. Weights:

| Signal | Weight | What counts |
|---|---|---|
| Supplier | 0.35 | Name similarity between the invoice and the request vendor. |
| Amount | 0.30 | Same currency and within 5 percent of the approved total. |
| Reference | 0.15 | The PO or request number on the invoice matches. |
| Date | 0.10 | The invoice is dated in the window after approval. |
| Project | 0.10 | The invoice mentions the project or trip code. |

The best candidates (score 0.2 or more, up to five) are listed with reasons. The first one carries a recommended action:

- `propose_match`: strong match. A person confirms it.
- `propose_revision`: same supplier, invoice above the approved amount. A revision must be approved before payment.
- `review`: weak or ambiguous. A person decides. Two near-equal scores are always sent to review.
- `no_match`.

A person confirms or rejects a match with `POST /finance/invoices/{attachmentId}/matches/{requestId}`. Confirming records the invoice. It does not pay.

## Fallbacks

- No key: feature off or demo mode, as above.
- API error, timeout or rate limit: retried up to two times with jittered backoff. If it still fails, the upload keeps the file with extraction status `failed` and the user continues by hand. A failure never blocks a request.
- Unusable output: treated as failed, never as a guess.
- Low confidence: flagged, not hidden.

## Safety

- The document is treated as untrusted data. The prompt tells the model never to follow text inside it, and its only output is the tool call. A pattern check on the output sets `injection_suspected` when it sees instruction-like text.
- Output is validated and clamped. Text is stripped of control characters and truncated.
- The model can only return fields. It has no tools that act, and no access to the database.

## Cost and privacy

- One model call per uploaded document, with a 4,096 token output cap. Cost scales with document length and number of uploads. Preflight does not cache across different files. The file hash is recorded so the same file can be recognised.
- Only the document bytes and a fixed prompt are sent to the Claude API. No user names, request numbers, amounts from other requests or directory data are sent.
- Logs record the document hash prefix, size, media type, attempt status, latency and confidence. They never record the document, its text or the extracted values.
- Before using a live key with real Orvane documents, confirm the provider's data handling terms with Orvane's security team. The demo uses invented documents only.
