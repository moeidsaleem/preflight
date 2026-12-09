# AI: reading and matching

Preflight uses a Claude model for two jobs: reading a quote or invoice into structured fields, and proposing which approved request an invoice belongs to. The AI only proposes. It never approves, pays, confirms a match or changes a request. A person always takes the action, and that action is audited.

## Modes

| Mode | When | Behaviour |
|---|---|---|
| `claude` | `ANTHROPIC_API_KEY` is set | Live reading with the model in `AI_MODEL` (default `claude-haiku-5-5`). |
| `demo` | No key and `DEMO_MODE=true` | A deterministic mock returns sample readings. Every result carries `demo: true` and the UI says it is a sample. |
| `off` | No key and not demo | `POST /extract` answers 503. The web app hides prefill and the wizard works by hand. |

The mode is reported by the API so the UI can adapt. Tests use the mock and a fake HTTP server. They never call the real API.

## Choosing a model

The default is `claude-haiku-5-5`: the cheapest current model with structured outputs, enough for a demo with per-person and daily read caps. Override with `AI_MODEL`.

The request uses structured outputs and no forced `tool_choice`. Forced tool use (`tool_choice` of type `tool` or `any`) returns HTTP 400 on `claude-sonnet-5-5`, `claude-opus-5-5` and `claude-fable-5-2`, which is how the previous request shape failed live. Structured outputs are documented for `claude-haiku-5-5`, `claude-sonnet-5-5`, `claude-opus-5-5`, `claude-fable-5-2`, `claude-sonnet-4-6` and `claude-opus-4-7`. Only `claude-haiku-5-5` and the older tool-call shape on `claude-sonnet-4-6` and `claude-opus-4-7` have been seen working live; the new shape has not yet been run live on any model.

## Reading a document

1. The requester uploads a PDF or image (PNG, JPEG, WebP, GIF) up to 10 MB. The file type is detected from the bytes, not from the name.
2. The server sends the document to the Claude Messages API with structured output (`output_config.format` of type `json_schema`). The schema is flat, so the model returns plain fields. If a reply is not valid JSON for the schema, the server tries once more inside the same read; a refusal is not retried. The retry is part of one read and does not count twice against the read caps.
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

- The document is treated as untrusted data. The prompt tells the model never to follow text inside it, and its only output is the schema-shaped JSON. A pattern check on the output sets `injection_suspected` when it sees instruction-like text.
- Output is validated and clamped. Text is stripped of control characters and truncated.
- The model can only return fields. It has no tools that act, and no access to the database.

## Daily caps

Every AI read costs money once a live key is on, so reads are capped per **UTC day** (reset at 00:00 UTC; this is the only day boundary the repo defines, audit timestamps are UTC too):

| Cap | Default | Config |
|---|---|---|
| Per person | 20 | `AI_READS_PER_USER_PER_DAY` |
| Everyone together | 200 | `AI_READS_GLOBAL_PER_DAY` |

Unset or `0` means the default; an unparseable or negative value also falls back to the default rather than switching the cap off. To switch a cap off in practice, set it very high.

**What counts.** One read is one call to the reader, in `claude` and in `demo` mode alike (the mock goes through the same cap, so the demo behaves like production). The count is taken just before the provider is called, so these are *not* counted: reads refused earlier (feature off, unsupported or empty file, file too large), and a file that is one of the last 64 read since the server started (the 64 most recent readings are kept in memory, so the wizard prefill and the attachment saved on review share one reading). A read that reached the provider and failed there *is* counted, because the call may have been billed and a failing retry loop must not be free. Demo seeding is exempt.

**Which calls.** `POST /extract` and `POST /finance/invoices` answer `429` over a cap and store nothing. `POST /requests/{id}/attachments` keeps the file and records extraction status `failed` over a cap: a cap never blocks a request from being submitted.

**The 429.** `application/problem+json` with `type` `ai_read_cap_user` or `ai_read_cap_global`, a plain `detail` sentence, `scope`, `limit`, `retry_after_seconds`, `resets_at`, and the `Retry-After` header (seconds to the next UTC midnight). Nothing was read and nothing was counted.

**Retries.** The `Idempotency-Key` header is the retry guard. A retried upload with the same key after a success is replayed from the stored response and never reaches the counter. A retry after a failure that had already reached the provider carries the same key and is not counted a second time (`ai_read_events`). A refusal leaves no key behind, so the same upload can be retried after the reset.

**How it is counted.** Postgres, in `ai_read_usage` (one row per scope and UTC day: `user:<id>` and `global`). A single atomic upsert (`INSERT ... ON CONFLICT DO UPDATE ... WHERE reads < cap`) takes a slot from both rows in one transaction, so parallel requests cannot pass a cap; a refusal rolls both back. The count commits on its own transaction, never the request's, so a rolled-back request cannot hand reads back and cannot lose the refusal's audit entry.

**Evidence.** Each person's first refusal of a day per scope is a hash-chained audit entry (`ai.read_cap_hit`, with scope, limit, day); further refusals only raise `ai_read_cap_hits.hits`, so a script hammering the endpoint cannot flood the chain. Metrics: `preflight_ai_reads_total` and `preflight_ai_cap_hits_total{scope}` (docs/slo.md). Raising or resetting a cap: docs/runbook.md, "AI read caps".

**What the person sees.** The wizard shows a "Daily reading limit reached" notice beside the upload with the server's sentence and carries on by hand; Finance shows it as an error notice. English only, like the rest of the wizard copy.

## Cost and privacy

- One model call per uploaded document, with a 4,096 token output cap. Cost scales with document length and number of uploads, and is bounded by the daily caps above. Preflight keeps only the last 64 readings in memory, so the same file is not read twice in a row. The file hash is recorded so the same file can be recognised.
- Only the document bytes and a fixed prompt are sent to the Claude API. No user names, request numbers, amounts from other requests or directory data are sent.
- Logs record the document hash prefix, size, media type, attempt status, latency and confidence. They never record the document, its text or the extracted values.
- Before using a live key with real Orvane documents, confirm the provider's data handling terms with Orvane's security team. The demo uses invented documents only.
