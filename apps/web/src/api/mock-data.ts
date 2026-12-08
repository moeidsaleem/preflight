import type { Category, Project, Role, Site, User } from './types'

export const uid = (kind: string, n: number) =>
  `${kind.padEnd(4, '0').slice(0, 4).replace(/[^0-9a-f]/g, (c) => c.charCodeAt(0).toString(16).slice(-1))}0000-0000-4000-8000-${String(n).padStart(12, '0')}`

export const DEPTS: Record<string, string> = {
  exec: 'Executive', fin: 'Finance', tech: 'Technology', ops: 'Operations', trade: 'Trading', people: 'People', legal: 'Legal and Compliance',
}

export const SITES: Site[] = [
  { id: uid('ae01', 1), code: 'DXB', name: 'Dubai HQ', country: 'AE', currency: 'AED', lat: 25.07, lon: 55.14, is_hq: true, timezone: 'Asia/Dubai' },
  { id: uid('ae01', 2), code: 'LUB', name: 'Lubumbashi', country: 'CD', currency: 'CDF', lat: -11.66, lon: 27.48, is_hq: false },
  { id: uid('ae01', 3), code: 'KWZ', name: 'Kolwezi', country: 'CD', currency: 'CDF', lat: -10.71, lon: 25.47, is_hq: false },
  { id: uid('ae01', 4), code: 'DAR', name: 'Dar es Salaam', country: 'TZ', currency: 'TZS', lat: -6.79, lon: 39.21, is_hq: false },
  { id: uid('ae01', 5), code: 'NBO', name: 'Nairobi', country: 'KE', currency: 'KES', lat: -1.29, lon: 36.82, is_hq: false },
  { id: uid('ae01', 6), code: 'JNB', name: 'Johannesburg', country: 'ZA', currency: 'ZAR', lat: -26.2, lon: 28.05, is_hq: false },
  { id: uid('ae01', 7), code: 'KIN', name: 'Kinshasa', country: 'CD', currency: 'CDF', lat: -4.44, lon: 15.27, is_hq: false },
]
const site = (code: string) => SITES.find((s) => s.code === code)!

type P = [key: string, name: string, title: string, dept: string, siteCode: string, mgr: string | null, roles: Role[]]
const PEOPLE: P[] = [
  ['nadia', 'Nadia Frost', 'Chief Operating Officer', 'exec', 'DXB', null, ['coo', 'manager', 'dept_head']],
  ['tom', 'Tom Becker', 'Head of Finance', 'fin', 'DXB', 'nadia', ['finance', 'dept_head', 'manager']],
  ['daniel', 'Daniel Reyes', 'Technology Lead', 'tech', 'DXB', 'nadia', ['it_approver', 'dept_head', 'manager']],
  ['omar', 'Omar Haddad', 'Chief of Staff', 'exec', 'DXB', 'nadia', ['manager']],
  ['priya', 'Priya Nair', 'Director of Operations', 'ops', 'DXB', 'nadia', ['manager', 'dept_head']],
  ['sofia', 'Sofia Marin', 'Finance Analyst', 'fin', 'DXB', 'tom', ['finance']],
  ['karim', 'Karim Saleh', 'Systems Administrator', 'tech', 'DXB', 'daniel', ['admin']],
  ['elena', 'Elena Petrova', 'Internal Auditor', 'legal', 'DXB', 'nadia', ['auditor']],
  ['fatima', 'Fatima Al Zaabi', 'Head of People', 'people', 'DXB', 'nadia', ['manager', 'dept_head']],
  ['amara', 'Amara Okafor', 'Site Manager, Kolwezi', 'ops', 'KWZ', 'priya', ['manager']],
  ['joseph', 'Joseph Mwangi', 'Country Lead, Kenya', 'trade', 'NBO', 'nadia', ['manager', 'dept_head']],
  ['lucas', 'Lucas Mbeki', 'Process Engineer', 'ops', 'LUB', 'amara', []],
  ['grace', 'Grace Kimaro', 'Logistics Coordinator', 'ops', 'DAR', 'priya', []],
  ['hassan', 'Hassan Idris', 'Commodity Trader', 'trade', 'DXB', 'joseph', []],
  ['mia', 'Mia Fontaine', 'Compliance Officer', 'legal', 'DXB', 'nadia', ['manager']],
  ['leila', 'Leila Haddad', 'Procurement Analyst', 'ops', 'LUB', 'amara', []],
]
export const KEYS = PEOPLE.map((p) => p[0])
export const U: Record<string, User> = {}
PEOPLE.forEach(([key, name, title, dept, sc, mgr, roles], i) => {
  U[key] = {
    id: uid('c0de', i + 1),
    email: `${name.toLowerCase().replace(/ /g, '.')}@orvane.example`,
    display_name: name,
    title,
    manager_id: null,
    department_id: uid('de01', Object.keys(DEPTS).indexOf(dept) + 1),
    department_name: DEPTS[dept]!,
    site_id: site(sc).id,
    site_name: site(sc).name,
    roles: ['requester', ...roles],
    active: true,
    locale: 'en',
  }
  void mgr
})
PEOPLE.forEach(([key, , , , , mgr]) => {
  U[key]!.manager_id = mgr ? U[mgr]!.id : null
})

export const STORIES: Record<string, string> = {
  nadia: 'COO. Approves above the threshold, away this week with Omar covering.',
  tom: 'Head of Finance. Releases payments, acknowledges small revisions.',
  daniel: 'Technology Lead. Reviews every IT request, any amount.',
  omar: 'Chief of Staff. Delegate for Nadia: approvals show "on behalf of".',
  priya: 'Reports to the COO. Her requests are approved once, not twice.',
  sofia: 'Finance Analyst. Records payments.',
  karim: 'Administrator. Policy, categories, users, SCIM, dead letters.',
  elena: 'Internal Auditor. Read-only audit, hash chain, CSV export.',
  fatima: 'Head of People. Sensitive requests stay hidden from others.',
  amara: 'Site Manager, Kolwezi. Approves for her site on the phone.',
  joseph: 'Country Lead, Kenya. Leads the Nairobi trading mission trip.',
  lucas: 'Process Engineer, Lubumbashi. Raises requests in CDF.',
  grace: 'Logistics Coordinator, Dar es Salaam. Raises requests in TZS.',
  hassan: 'Commodity Trader. Travel requests for the trading mission.',
  mia: 'Compliance Officer. Manager and approver.',
  leila: 'Procurement Analyst, Lubumbashi. Raises an IT request in CDF with a quote.',
}

export const CATEGORIES: Category[] = [
  ['it-sw', 'IT and Software', true, 'project'],
  ['it-hw', 'IT Hardware', true, null],
  ['travel', 'Travel', false, 'trip'],
  ['prof', 'Professional Services', false, null],
  ['equip', 'Site Equipment', false, null],
  ['logi', 'Logistics and Freight', false, null],
  ['train', 'Training', false, null],
  ['fac', 'Facilities', false, null],
  ['mkt', 'Marketing and Events', false, null],
  ['other', 'Other', false, null],
].map(([code, name, isIt, tag], i) => ({
  id: uid('ca01', i + 1), code: code as string, name: name as string, is_it: isIt as boolean,
  requires_tag: tag as 'project' | 'trip' | null, active: true, sort: i,
}))

const proj = (n: number, kind: 'project' | 'trip', code: string, name: string, owner: string, siteCode: string, budget: number | null, committed: number, approved: number, paid: number): Project => ({
  id: uid('b001', n), kind, code, name, owner_id: U[owner]!.id, department_id: U[owner]!.department_id, site_id: site(siteCode).id,
  budget_usd_minor: budget, committed_usd_minor: committed, approved_usd_minor: approved, paid_usd_minor: paid, status: 'active',
})
export const PROJECTS: Project[] = [
  proj(1, 'project', 'ATLAS', 'ATLAS Finance System', 'daniel', 'DXB', 25000000, 8420000, 8420000, 2100000),
  proj(2, 'project', 'KOLWEZI-NET', 'KOLWEZI Plant Connectivity', 'daniel', 'KWZ', 9000000, 4100000, 3650000, 1200000),
  proj(3, 'project', 'LUB-TAIL', 'LUB Tailings Reprocessing Study', 'priya', 'LUB', 40000000, 12800000, 11400000, 6900000),
  proj(4, 'project', 'PEOPLE-HRIS', 'PEOPLE HRIS Replacement', 'fatima', 'DXB', 6000000, 1900000, 1900000, 0),
  proj(5, 'trip', 'T-INDABA', 'Mining Indaba Cape Town', 'joseph', 'JNB', 2200000, 1480000, 1480000, 640000),
  proj(6, 'trip', 'T-KWZ-Q1', 'Kolwezi Site Visit Q1', 'amara', 'KWZ', 1500000, 720000, 720000, 0),
  proj(7, 'trip', 'T-NBO', 'DXB to NBO Trading Mission', 'hassan', 'NBO', 1800000, 960000, 960000, 0),
]

export const FX: Record<string, number> = { USD: 1, AED: 0.2723, CDF: 0.00035, TZS: 0.00039, KES: 0.00775, ZAR: 0.056 }
