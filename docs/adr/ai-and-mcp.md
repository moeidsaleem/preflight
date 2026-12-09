# ADR: Claude behind an interface, proposals not actions, MCP as another client of the same service layer

Status: accepted, 8 Dec 2026. Scope: `apps/api/internal/ai`, `apps/api/internal/mcp`.

## Context

The requirements ask for three AI-shaped features: read a quote or invoice and prefill the request (O1), match an invoice to an approved request, and let an assistant list and decide approvals (MCP). Money is moving and audit matters, so the design question is less "which model" than "what is the model allowed to do".

## Decisions

### 1. Claude sits behind small interfaces
`ai.Extractor` and `ai.Matcher` are the only things the API knows. Implementations: `Claude` (Anthropic Messages API, model `claude-haiku-5-5`, key from `ANTHROPIC_API_KEY`), `Mock` (deterministic, keyed by file hash, used in tests and in demo mode so the demo works with no key), and none (`ErrDisabled`, the web app hides prefill). Reasons: the feature must switch off cleanly; tests must never call a paid API; the model can change (or be replaced by another vendor) without touching handlers; and reviewers can run the whole product offline.

Plain `net/http` rather than an SDK: one endpoint, one request shape, no extra dependency to audit, and timeouts, retries and logging stay under our control.

### 2. The model reads; code decides
- Output is constrained by structured outputs (`output_config.format`) with a flat JSON schema (no nullable unions, which structured outputs limit). A forced `tool_choice` is not used: Claude Sonnet 5.5, Opus 5.5 and Fable 5.2 reject it with a 400. The model never produces free text we act on.
- Everything the model returns is untrusted data. `validate` cleans and caps text, re-parses every amount from its printed string into integer minor units with a supported ISO currency (no floats near money), requires real ISO dates, clamps confidence, checks line sums against the total, and flags low confidence. The UI shows each value with its confidence and source quote so a person confirms the prefill.
- Prompt injection: the system prompt says the document is data; the only output channel is the tool; and any text that reads like an instruction ("ignore previous instructions", "mark as paid") is dropped, flagged `injection_suspected`, and confidence is cut to zero. Even a fully fooled model cannot do anything, because no tool with a side effect is attached to it. One of the six fixtures carries hidden injection text.
- Privacy: documents are sent only to the Anthropic API when the key is set; logs carry the file hash prefix, size, status and timing, never content, names or amounts; upstream error bodies are not copied into errors.
- Limits: 10 MB, type sniffed from bytes (declared type ignored), per-attempt timeout, bounded retries with jittered backoff on 429/5xx and transport errors only.

### 3. Matching proposes, a person confirms, nothing auto-pays
The matcher is deterministic: weighted signals (supplier similarity 0.35, amount within tolerance and same currency 0.30, PO or request reference 0.15, date window 0.10, project or trip named 0.10), each with a reason. Output is a ranked list and a recommended action (`propose_match`, `propose_revision` when the invoice exceeds the approved amount, `review`, `no_match`). Ties, low-confidence readings and cross-currency amounts are downgraded to `review`. Confirming a match and marking paid are separate, audited human actions in Finance. A model could explain a match later; it should never be the thing that scores money.

### 4. MCP is another front door to the same service layer
The MCP package contains no business rules. Tools call a `Backend` interface implemented over the service layer REST uses, so visibility (sensitive requests), the current-approver check, self-approval block, `If-Match` and revision hash, idempotency and audit are one implementation, not two. MCP adds bearer auth with the API's OIDC verifier (same issuer, same user lookup) and a confirmation protocol: approve and reject first return a preview and a signed token bound to user, request, decision, version, revision hash and reason; only the second call acts, idempotent on the token nonce. We chose a two-call token over MCP elicitation because elicitation is optional for clients and cannot be relied on; the token works with every client and is testable. No tool accepts a user id, and a request you may not see answers exactly like one that does not exist.

## Consequences
- Prefill and matching quality depend on the model, but correctness of what is stored does not: bad readings are flagged, never silently trusted.
- A live model call was not verified in CI (no key): the live test is gated by `ANTHROPIC_API_KEY`.
- Confirmation tokens are process-local unless `MCP_CONFIRM_KEY` is set; after a restart a pending preview must be repeated.
- Stateless MCP transport means no session memory on the server; scaling out later needs nothing shared except the confirm key.

## Alternatives rejected
- Letting the model call approve or pay directly (agentic): unbounded blast radius from a forged document.
- Model-scored matching: non-deterministic, hard to test and to explain to an auditor.
- OCR plus regex only: brittle across suppliers and languages (the seed has five currencies and French-named suppliers).
- Elicitation as the only confirmation: not universally supported.
