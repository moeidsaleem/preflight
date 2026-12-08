import { Api, type Json } from "./api";

export const USD = (v: number) => Math.round(v * 100);
export const handleOf = (u: { email: string }) => u.email.split("@")[0];

export interface Env { fx: Record<string, number>; cats: Record<string, Json>; projects: Json[]; sites: Record<string, Json> }

/** Reference data every scenario needs, read once through the API (seed is the source of truth). */
export async function loadEnv(a: Api): Promise<Env> {
  const fxRows = (await a.get("/fx-rates")).body as Json[];
  const fx = Object.fromEntries(fxRows.map((r) => [r.currency, Number(r.usd_per_unit ?? r.rate)]));
  fx.USD = 1;
  const cats = Object.fromEntries((await a.categories()).map((c) => [c.name, c]));
  const sites = Object.fromEntries((await a.sites()).map((s) => [s.code, s]));
  return { fx, cats, projects: await a.projects(), sites };
}

export const cat = (e: Env, re: RegExp) => {
  const c = Object.values(e.cats).find((x) => re.test(x.name));
  if (!c) throw new Error(`category ${re} missing`);
  return c;
};

/** Local-currency minor units worth `usd` dollars at the seeded rate. */
export const localMinor = (e: Env, currency: string, usd: number) => Math.round((usd / e.fx[currency]) * 100);

export const uniq = (s: string) => `${s} [e2e ${new Date().toISOString().slice(11, 19)}-${Math.random().toString(36).slice(2, 6)}]`;

export function stepsByKind(d: Json) {
  return Object.fromEntries((d.steps as Json[]).filter((s) => !s.superseded).map((s) => [s.kind, s]));
}

/** Walk a request through the approvers that the route says are pending, in order. Returns the final detail. */
export async function approveAll(requester: Api, id: string): Promise<Json> {
  for (let guard = 0; guard < 8; guard++) {
    const d = await requester.detail(id);
    if (["approved", "rejected", "withdrawn", "paid", "invoiced"].includes(d.status)) return d;
    const pending = (d.steps as Json[]).find((s) => s.status === "pending");
    if (!pending) return d;
    const who = await Api.as(pendingHandle(pending));
    const r = await who.approve(id);
    if (r.status !== 200) throw new Error(`approve by ${who.handle} failed ${r.status}: ${JSON.stringify(r.body)}`);
  }
  throw new Error("route did not complete");
}
const HANDLES: Record<string, string> = {};
export function rememberHandles(users: Json[]) { for (const u of users) HANDLES[u.display_name] = u.email.split("@")[0]; }
export const pendingHandle = (step: Json) => {
  const h = HANDLES[step.approver.display_name];
  if (!h) throw new Error(`unknown approver ${step.approver.display_name}; call rememberHandles first`);
  return h;
};

/** Approve everything waiting for this approver so a new request is the only card in their inbox. */
export async function drain(approver: Api): Promise<number> {
  let n = 0;
  for (let guard = 0; guard < 60; guard++) {
    const cards = await approver.waiting();
    if (!cards.length) return n;
    for (const c of cards) {
      const r = await approver.post(`/approvals/${c.step.id}/approve`, { revision_hash: c.request.revision.content_hash, confirm_hold: true }, { ifMatch: c.request.version });
      if (r.status === 200) n++;
    }
  }
  return n;
}
