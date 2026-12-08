import type { Page, TestInfo } from "@playwright/test";
import { mkdirSync } from "node:fs";
import { SHOTS } from "./env";

/** Collects console errors and failed same-origin API calls (point 25: no console errors, no 5xx). */
// E2E_IGNORE_CONSOLE (regex) is for triage only; the acceptance run uses none.
const IGNORE = process.env.E2E_IGNORE_CONSOLE ? new RegExp(process.env.E2E_IGNORE_CONSOLE) : null;
export function watchConsole(page: Page): string[] {
  const errors: string[] = [];
  page.on("console", (m) => {
    if (m.type() !== "error") return;
    const t = m.text();
    if (IGNORE?.test(t)) return;
    if (/favicon|Failed to load resource: the server responded with a status of (401|403|404)/.test(t)) return; // sign-in probes
    errors.push(t);
  });
  page.on("pageerror", (e) => errors.push(String(e)));
  page.on("response", (r) => { if (r.status() >= 500) errors.push(`${r.status()} ${r.url()}`); });
  return errors;
}

let projectName = "";
export async function shot(page: Page, name: string, info?: TestInfo) {
  mkdirSync(SHOTS, { recursive: true });
  projectName = info?.project.name ?? (page.viewportSize()?.width && page.viewportSize()!.width < 500 ? "mobile" : "desktop");
  await page.screenshot({ path: `${SHOTS}${name}.${projectName}.png`, fullPage: false }).catch(() => undefined);
}

export const isMobile = (page: Page) => (page.viewportSize()?.width ?? 1440) < 600;

/** On the phone the account block lives behind the "More" button. */
export async function openAccountMenu(page: Page) {
  if (await page.getByTestId("user-menu").first().isVisible()) return;
  await page.getByRole("button", { name: "More" }).click();
}
