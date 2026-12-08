import { randomUUID } from "node:crypto";
import { BASE_URL, SCIM_TOKEN } from "./env";
import { tokenFor } from "./auth";

export type Json = Record<string, any>;
export interface Res<T = any> { status: number; body: T; headers: Headers }

/** Thin typed-ish client for /api/v1 as one demo persona. Mutations always carry an Idempotency-Key. */
export class Api {
  handle: string;
  private token: string;
  private constructor(handle: string, token: string) { this.handle = handle; this.token = token; }
  static async as(handle: string) { return new Api(handle, await tokenFor(handle)); }

  async req<T = any>(method: string, path: string, o: { body?: unknown; ifMatch?: number | string; key?: string; query?: Record<string, string | number | undefined>; raw?: boolean } = {}): Promise<Res<T>> {
    const url = new URL(`${BASE_URL}/api/v1${path}`);
    for (const [k, v] of Object.entries(o.query ?? {})) if (v !== undefined) url.searchParams.set(k, String(v));
    const headers: Record<string, string> = { authorization: `Bearer ${this.token}`, accept: "application/json" };
    if (method !== "GET" && method !== "HEAD") headers["idempotency-key"] = o.key ?? randomUUID();
    if (o.ifMatch !== undefined) headers["if-match"] = String(o.ifMatch);
    let body: BodyInit | undefined;
    if (o.body instanceof FormData) body = o.body;
    else if (o.body !== undefined) { headers["content-type"] = "application/json"; body = JSON.stringify(o.body); }
    const res = await fetch(url, { method, headers, body });
    const text = await res.text();
    let parsed: any = text;
    try { parsed = text ? JSON.parse(text) : null; } catch { /* csv or html */ }
    return { status: res.status, body: parsed, headers: res.headers };
  }
  get = <T = any>(p: string, query?: Record<string, string | number | undefined>) => this.req<T>("GET", p, { query });
  post = <T = any>(p: string, body?: unknown, o: { ifMatch?: number | string; key?: string } = {}) => this.req<T>("POST", p, { body, ...o });

  // --- domain helpers ---
  async me() { return (await this.get("/me")).body; }
  async categories(): Promise<Json[]> { return (await this.get("/categories")).body; }
  async category(name: RegExp | string) {
    const all = await this.categories();
    const c = all.find((x) => (typeof name === "string" ? x.name === name : name.test(x.name)));
    if (!c) throw new Error(`category ${name} not found in ${all.map((x) => x.name).join(", ")}`);
    return c;
  }
  async projects(): Promise<Json[]> { return (await this.get("/projects")).body; }
  async project(code: RegExp | string) {
    const all = await this.projects();
    const p = all.find((x) => (typeof code === "string" ? x.code === code : code.test(x.code + " " + x.name)));
    if (!p) throw new Error(`project ${code} not found`);
    return p;
  }
  async sites(): Promise<Json[]> { return (await this.get("/sites")).body; }
  async users(): Promise<Json[]> { const b = (await this.get("/users")).body; return Array.isArray(b) ? b : b.items; }
  async userByHandle(handle: string) {
    const u = (await this.users()).find((x) => x.email.startsWith(handle + "@"));
    if (!u) throw new Error(`user ${handle} not found`);
    return u;
  }

  /** Create + submit. Returns the RequestDetail after submit. */
  async raise(input: Json): Promise<Json> {
    if (!input.project_id) {
      const c = (await this.categories()).find((x) => x.id === input.category_id);
      if (c?.is_it) input = { ...input, project_id: (await this.project("ATLAS")).id };
      else if (c?.code === "TRAVEL") input = { ...input, project_id: (await this.projects()).find((p) => p.code === "INDABA-27")!.id };
    }
    const created = await this.post("/requests", input);
    if (created.status !== 201) throw new Error(`create failed ${created.status}: ${JSON.stringify(created.body)}`);
    const sub = await this.post(`/requests/${created.body.id}/submit`, undefined, { ifMatch: created.body.version });
    if (sub.status !== 200) throw new Error(`submit failed ${sub.status}: ${JSON.stringify(sub.body)}`);
    return sub.body;
  }
  async detail(id: string): Promise<Json> { return (await this.get(`/requests/${id}`)).body; }
  async waiting(): Promise<Json[]> { return (await this.get("/approvals", { state: "waiting_for_me" })).body; }
  async cardFor(requestId: string): Promise<Json | undefined> { return (await this.waiting()).find((c) => c.request.id === requestId); }

  /** Approve the step this persona has waiting on the request. */
  async approve(requestId: string, extra: Json = {}): Promise<Res> {
    const card = await this.cardFor(requestId);
    if (!card) throw new Error(`${this.handle} has no waiting step on ${requestId}`);
    const d = card.request;
    return this.post(`/approvals/${card.step.id}/approve`, { revision_hash: d.revision.content_hash, confirm_hold: true, ...extra }, { ifMatch: d.version });
  }
}

export const fx = async (a: Api) => Object.fromEntries(((await a.get("/fx-rates")).body as Json[]).map((r) => [r.currency, Number(r.usd_per_unit ?? r.rate)]));

export async function scim(method: string, path: string, body?: unknown): Promise<Res> {
  const res = await fetch(`${BASE_URL}/scim/v2${path}`, { method, headers: { authorization: `Bearer ${SCIM_TOKEN}`, "content-type": "application/scim+json" }, body: body ? JSON.stringify(body) : undefined });
  const text = await res.text();
  return { status: res.status, body: text ? JSON.parse(text) : null, headers: res.headers };
}

/** MCP over streamable HTTP, JSON-RPC. */
export async function mcp(handle: string, method: string, params?: unknown, id = 1): Promise<Json> {
  const res = await fetch(`${BASE_URL}/mcp`, {
    method: "POST",
    headers: { authorization: `Bearer ${await tokenFor(handle)}`, "content-type": "application/json", accept: "application/json, text/event-stream" },
    body: JSON.stringify({ jsonrpc: "2.0", id, method, params }),
  });
  const text = await res.text();
  const line = text.startsWith("event:") || text.includes("\ndata:") ? text.split("\n").find((l) => l.startsWith("data:"))!.slice(5) : text;
  return { status: res.status, ...JSON.parse(line) };
}
