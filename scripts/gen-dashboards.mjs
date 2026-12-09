#!/usr/bin/env node
// Generates provisioned Grafana dashboards (dashboards-as-code) into deploy/grafana/dashboards.
// Metric names are the contract in docs/slo.md. OTel HTTP semconv names, Prometheus-normalised.
import { mkdirSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const out = resolve(dirname(fileURLToPath(import.meta.url)), "../deploy/grafana/dashboards");
mkdirSync(out, { recursive: true });
const PROM = { type: "prometheus", uid: "pf-prom" };
const LOKI = { type: "loki", uid: "pf-loki" };
const TEMPO = { type: "tempo", uid: "pf-tempo" };

let id = 0;
const panel = (title, expr, o = {}) => ({
  id: ++id, title, type: o.type ?? "timeseries", datasource: o.ds ?? PROM,
  gridPos: { x: o.x ?? 0, y: o.y ?? 0, w: o.w ?? 12, h: o.h ?? 8 },
  fieldConfig: { defaults: { unit: o.unit ?? "short", ...(o.min !== undefined ? { min: o.min, max: o.max } : {}), color: { mode: "palette-classic" } }, overrides: [] },
  options: o.options ?? {},
  targets: (Array.isArray(expr) ? expr : [expr]).map((e, i) => (typeof e === "string" ? { refId: String.fromCharCode(65 + i), expr: e, legendFormat: o.legend ?? "" } : { refId: String.fromCharCode(65 + i), ...e })),
  ...(o.description ? { description: o.description } : {}),
});
const stat = (title, expr, o = {}) => panel(title, expr, { ...o, type: "stat", w: o.w ?? 6, h: o.h ?? 4, options: { reduceOptions: { calcs: ["lastNotNull"] }, colorMode: "none", graphMode: "area" } });
const dash = (uid, title, panels, tags = []) => ({
  uid, title, tags: ["preflight", ...tags], schemaVersion: 39, version: 1, editable: false, timezone: "browser",
  refresh: "30s", time: { from: "now-6h", to: "now" }, templating: { list: [] }, annotations: { list: [] }, panels,
});
const write = (name, d) => writeFileSync(`${out}/${name}.json`, JSON.stringify(d, null, 2) + "\n");

const dur = "http_server_request_duration_seconds";

// 1. RED per endpoint
write("preflight-red", dash("pf-red", "Preflight: RED per endpoint", [
  stat("Requests / s", `sum(rate(${dur}_count[5m]))`, { x: 0, y: 0, unit: "reqps" }),
  stat("Error ratio (5xx)", `sum(rate(${dur}_count{http_response_status_code=~"5.."}[5m])) / clamp_min(sum(rate(${dur}_count[5m])), 1e-9)`, { x: 6, y: 0, unit: "percentunit" }),
  stat("p95 latency", `histogram_quantile(0.95, sum by (le) (rate(${dur}_bucket[5m])))`, { x: 12, y: 0, unit: "s" }),
  stat("Approve p95 (SLO < 300 ms)", `histogram_quantile(0.95, sum by (le) (rate(${dur}_bucket{http_route=~".*/approve",http_request_method="POST"}[5m])))`, { x: 18, y: 0, unit: "s" }),
  panel("Rate by route", `sum by (http_route) (rate(${dur}_count[5m]))`, { x: 0, y: 4, unit: "reqps", legend: "{{http_route}}" }),
  panel("Errors by route (5xx / s)", `sum by (http_route) (rate(${dur}_count{http_response_status_code=~"5.."}[5m]))`, { x: 12, y: 4, unit: "reqps", legend: "{{http_route}}" }),
  panel("p50 / p95 / p99 by route", [
    { expr: `histogram_quantile(0.50, sum by (le, http_route) (rate(${dur}_bucket[5m])))`, legendFormat: "p50 {{http_route}}" },
    { expr: `histogram_quantile(0.95, sum by (le, http_route) (rate(${dur}_bucket[5m])))`, legendFormat: "p95 {{http_route}}" },
    { expr: `histogram_quantile(0.99, sum by (le, http_route) (rate(${dur}_bucket[5m])))`, legendFormat: "p99 {{http_route}}" },
  ], { x: 0, y: 12, w: 24, unit: "s" }),
  panel("Status codes", `sum by (http_response_status_code) (rate(${dur}_count[5m]))`, { x: 0, y: 20, unit: "reqps", legend: "{{http_response_status_code}}" }),
  panel("Application errors (logs)", { expr: `sum(count_over_time({service_name="preflight-api"} | json | level="ERROR" [5m]))`, datasource: LOKI, legendFormat: "errors" }, { x: 12, y: 20, ds: LOKI }),
], ["red"]));

// 2. Business metrics
write("preflight-business", dash("pf-business", "Preflight: business metrics", [
  stat("Requests submitted (24h)", `sum(increase(preflight_requests_submitted_total[24h]))`, { x: 0, y: 0 }),
  stat("Pending approvals now", `sum(preflight_approvals_pending)`, { x: 6, y: 0 }),
  stat("Overdue approvals", `sum(preflight_approvals_overdue)`, { x: 12, y: 0 }),
  stat("Notification failures (24h)", `sum(increase(preflight_notifications_failed_total[24h]))`, { x: 18, y: 0 }),
  panel("Requests submitted by category", `sum by (category) (increase(preflight_requests_submitted_total[1h]))`, { x: 0, y: 4, legend: "{{category}}" }),
  panel("Time to approve per step (p50 / p95)", [
    { expr: `histogram_quantile(0.50, sum by (le, step) (rate(preflight_approval_step_duration_seconds_bucket[1h])))`, legendFormat: "p50 {{step}}" },
    { expr: `histogram_quantile(0.95, sum by (le, step) (rate(preflight_approval_step_duration_seconds_bucket[1h])))`, legendFormat: "p95 {{step}}" },
  ], { x: 12, y: 4, unit: "s" }),
  panel("Pending per approver", `topk(10, preflight_approvals_pending)`, { x: 0, y: 12, type: "bargauge", legend: "{{approver}}", options: { orientation: "horizontal", reduceOptions: { calcs: ["lastNotNull"] } } }),
  panel("Overdue approvals", `sum(preflight_approvals_overdue)`, { x: 12, y: 12 }),
  panel("Notification failures by channel", `sum by (channel) (increase(preflight_notifications_failed_total[15m]))`, { x: 0, y: 20, legend: "{{channel}}" }),
  panel("Queue depth and lag", [
    { expr: `max(preflight_outbox_queue_depth)`, legendFormat: "outbox depth" },
    { expr: `max(preflight_outbox_lag_seconds)`, legendFormat: "outbox lag (s)" },
    { expr: `max(preflight_jobs_queue_depth)`, legendFormat: "jobs depth" },
  ], { x: 12, y: 20 }),
  panel("AI extraction confidence (p50 / p10)", [
    { expr: `histogram_quantile(0.50, sum by (le) (rate(preflight_ai_extraction_confidence_bucket[6h])))`, legendFormat: "p50" },
    { expr: `histogram_quantile(0.10, sum by (le) (rate(preflight_ai_extraction_confidence_bucket[6h])))`, legendFormat: "p10" },
  ], { x: 0, y: 28, unit: "percentunit", min: 0, max: 1 }),
  panel("Notifications sent within 2 min (SLO 99%)", `sum(rate(preflight_notification_delivery_seconds_bucket{le="120"}[1h])) / clamp_min(sum(rate(preflight_notification_delivery_seconds_count[1h])), 1e-9)`, { x: 12, y: 28, unit: "percentunit", min: 0, max: 1 }),
], ["business"]));

// 3. Overview (home): SLOs + health + traces + logs
write("preflight-overview", dash("pf-overview", "Preflight: overview", [
  stat("Approve p95 (target < 300 ms)", `histogram_quantile(0.95, sum by (le) (rate(${dur}_bucket{http_route=~".*/approve",http_request_method="POST"}[15m])))`, { x: 0, y: 0, unit: "s" }),
  stat("Notifications within 2 min (target 99%)", `sum(rate(preflight_notification_delivery_seconds_bucket{le="120"}[1h])) / clamp_min(sum(rate(preflight_notification_delivery_seconds_count[1h])), 1e-9)`, { x: 6, y: 0, unit: "percentunit" }),
  stat("5xx ratio", `sum(rate(${dur}_count{http_response_status_code=~"5.."}[15m])) / clamp_min(sum(rate(${dur}_count[15m])), 1e-9)`, { x: 12, y: 0, unit: "percentunit" }),
  stat("Pending approvals", `sum(preflight_approvals_pending)`, { x: 18, y: 0 }),
  panel("Request rate", `sum(rate(${dur}_count[5m]))`, { x: 0, y: 4, unit: "reqps" }),
  panel("Recent traces (click to email: open a trace, follow the outbox and notifier spans)", { datasource: TEMPO, queryType: "traceqlSearch", filters: [{ id: "svc", tag: "service.name", operator: "=", scope: "resource", value: ["preflight-api"], valueType: "string" }], limit: 20, tableType: "traces" }, { x: 12, y: 4, type: "table", ds: TEMPO }),
  panel("Application logs", { expr: `{service_name="preflight-api"}`, datasource: LOKI, queryType: "range" }, { x: 0, y: 12, w: 24, h: 10, type: "logs", ds: LOKI }),
  panel("Firing alerts", "", { x: 0, y: 22, w: 24, h: 6, type: "alertlist", ds: undefined, options: { alertInstanceLabelFilter: "", showInstances: true, stateFilter: { firing: true, pending: true } } }),
  stat("Audit chain verifies (1 = yes)", `max(preflight_audit_chain_ok)`, { x: 0, y: 28, w: 6, description: "Full recomputation of the keyed hash chain, every 15 minutes." }),
  stat("Audit anchor: entries at last anchor", `max(preflight_audit_anchor_seq)`, { x: 6, y: 28, w: 6, description: "Head sequence number published once a day." }),
  panel("Audit anchors (head hash, daily)", { expr: `max by (head_hash) (preflight_audit_anchor_seq)`, instant: true, format: "table" }, { x: 12, y: 28, w: 12, h: 4, type: "table", description: "Head hash and sequence of the audit chain, written daily to the log and here. Compare with the chain after any suspected tampering." }),
], ["overview"]));

// 4. Runtime / queue health
write("preflight-runtime", dash("pf-runtime", "Preflight: runtime, database and queue", [
  panel("Go goroutines / heap", [{ expr: `go_goroutine_count`, legendFormat: "goroutines" }, { expr: `go_memory_used_bytes`, legendFormat: "heap bytes" }], { x: 0, y: 0 }),
  panel("DB pool in use", `db_client_connections_usage{state="used"}`, { x: 12, y: 0 }),
  panel("DB query p95", `histogram_quantile(0.95, sum by (le) (rate(db_client_operation_duration_seconds_bucket[5m])))`, { x: 0, y: 8, unit: "s" }),
  panel("Outbox events published / s", `sum(rate(preflight_outbox_published_total[5m]))`, { x: 12, y: 8 }),
  panel("Dead letters", `max(preflight_dead_letters)`, { x: 0, y: 16 }),
  panel("River jobs by state", `sum by (state) (preflight_jobs_queue_depth)`, { x: 12, y: 16, legend: "{{state}}" }),
], ["runtime"]));
console.log("dashboards ->", out);
