/** Removes the static first paint once the real screen has painted. */
export function bootDone() {
  requestAnimationFrame(() => requestAnimationFrame(() => document.getElementById('boot-app')?.remove()))
}

export const NOW_ISO = () => new Date().toISOString()

const dtf = (locale: string, opts: Intl.DateTimeFormatOptions) =>
  new Intl.DateTimeFormat(locale, { numberingSystem: 'latn', ...opts })

export function formatDate(iso: string, locale = 'en-GB'): string {
  return dtf(locale, { day: '2-digit', month: 'short', year: 'numeric' }).format(new Date(iso))
}
export function formatDateTime(iso: string, locale = 'en-GB'): string {
  return dtf(locale, { day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'Asia/Dubai' }).format(new Date(iso))
}

export function ago(iso: string, now = Date.now()): string {
  const s = Math.max(0, Math.round((now - new Date(iso).getTime()) / 1000))
  if (s < 60) return 'just now'
  const m = Math.round(s / 60)
  if (m < 60) return `${m} min ago`
  const h = Math.round(m / 60)
  if (h < 48) return `${h} h ago`
  return `${Math.round(h / 24)} d ago`
}

/** First-paint wording; must match public/theme-init.js so the heading never changes size when the real sentence arrives. */
export const briefPlaceholder = (name: string) => `${dubaiGreeting()}${name ? ', ' + name : ''}. Your approvals, your open requests, what is overdue and what was approved this week are on their way to this screen.`

export function dubaiGreeting(date = new Date()): string {
  const h = Number(
    new Intl.DateTimeFormat('en-GB', { hour: 'numeric', hour12: false, timeZone: 'Asia/Dubai' }).format(date),
  )
  if (h < 12) return 'Good morning'
  if (h < 18) return 'Good afternoon'
  return 'Good evening'
}

/** "2026-11" as "November 2026". */
export function formatMonth(month: string, locale = 'en'): string {
  return new Intl.DateTimeFormat(locale === 'ar' ? 'ar-AE-u-nu-latn' : 'en-GB', { month: 'long', year: 'numeric', timeZone: 'UTC' }).format(new Date(`${month}-01T00:00:00Z`))
}
