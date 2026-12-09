import { MAILPIT_URL } from "./env";

const AUTH = process.env.MAILPIT_AUTH ?? (MAILPIT_URL.startsWith("https://") ? "reviewer:preflight-inbox" : "");
const headers: Record<string, string> = AUTH ? { Authorization: "Basic " + Buffer.from(AUTH).toString("base64") } : {};

export interface Mail { ID: string; Subject: string; Created: string; To: { Address: string }[]; Snippet: string }

export async function search(query: string): Promise<Mail[]> {
  const res = await fetch(`${MAILPIT_URL}/api/v1/search?query=${encodeURIComponent(query)}&limit=50`, { headers });
  if (!res.ok) throw new Error(`mailpit ${res.status}`);
  return ((await res.json()) as { messages: Mail[] }).messages;
}
export async function body(id: string): Promise<{ Text: string; HTML: string; Subject: string }> {
  return (await fetch(`${MAILPIT_URL}/api/v1/message/${id}`, { headers })).json() as any;
}
/** Wait until a mail to `to` whose subject or snippet matches `re` arrives (created after `since`). */
export async function waitForMail(to: string, re: RegExp, since = new Date(Date.now() - 5000), timeoutMs = 90_000): Promise<Mail> {
  const end = Date.now() + timeoutMs;
  for (;;) {
    const hit = (await search(`to:${to}`)).find((m) => new Date(m.Created) >= since && (re.test(m.Subject) || re.test(m.Snippet)));
    if (hit) return hit;
    if (Date.now() > end) throw new Error(`no mail to ${to} matching ${re} within ${timeoutMs}ms`);
    await new Promise((r) => setTimeout(r, 1500));
  }
}
export async function firstLink(id: string, hostRe: RegExp): Promise<string> {
  const m = await body(id);
  const link = (m.Text + " " + m.HTML).match(/https?:\/\/[^\s"'<>]+/g)?.find((l) => hostRe.test(l));
  if (!link) throw new Error("no matching link in mail");
  return link.replace(/&amp;/g, "&");
}
