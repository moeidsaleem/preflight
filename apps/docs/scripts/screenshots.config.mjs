// Screens captured for the role guides. Routes follow apps/web. persona: demo handle (password "preflight").
// prepare(page): optional steps before the capture.
const openFirstRequest = async (page) => {
  await page.goto(new URL('/requests', page.url()).href, { waitUntil: 'networkidle' });
  const link = page.locator('a[href^="/requests/"]:not([href="/requests/new"])').filter({ hasNotText: /playwright|e2e/i }).first();
  await link.click();
  await page.waitForLoadState('networkidle');
};
export const shots = [
  { name: 'signin', persona: null, path: '/sign-in' },
  { name: 'demo-switcher', persona: null, path: '/demo' },
  { name: 'requester-home', persona: 'leila.haddad', path: '/' },
  { name: 'requester-wizard', persona: 'leila.haddad', path: '/requests/new' },
  { name: 'requester-requests', persona: 'leila.haddad', path: '/requests' },
  { name: 'requester-detail', persona: 'leila.haddad', path: '/requests', prepare: openFirstRequest },
  { name: 'manager-inbox', persona: 'amara.okafor', path: '/inbox' },
  { name: 'it-inbox', persona: 'daniel.reyes', path: '/inbox' },
  { name: 'coo-home', persona: 'nadia.frost', path: '/' },
  { name: 'coo-inbox', persona: 'nadia.frost', path: '/inbox' },
  { name: 'coo-dashboard', persona: 'nadia.frost', path: '/dashboard' },
  { name: 'coo-delegation', persona: 'nadia.frost', path: '/delegation' },
  { name: 'coo-project', persona: 'nadia.frost', path: '/projects' },
  { name: 'finance-queue', persona: 'tom.becker', path: '/finance' },
  { name: 'admin-policy', persona: 'karim.saleh', path: '/admin?tab=policy' },
  { name: 'admin-categories', persona: 'karim.saleh', path: '/admin?tab=categories' },
  { name: 'admin-scim', persona: 'karim.saleh', path: '/admin?tab=scim' },
  { name: 'admin-queue', persona: 'karim.saleh', path: '/admin?tab=queue' },
  { name: 'auditor-audit', persona: 'elena.petrova', path: '/audit' },
];
export const viewports = [
  { key: 'desktop', width: 1440, height: 900 },
  { key: 'mobile', width: 390, height: 844 },
];
export const themes = ['light', 'dark'];
