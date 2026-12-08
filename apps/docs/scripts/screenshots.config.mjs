// Screens captured for the role guides. Routes follow apps/web; adjust here when they change.
// persona: demo handle (password "preflight"). prepare(page): optional steps before the capture.
export const shots = [
  { name: 'signin', persona: null, path: '/', note: 'Sign-in with the person switcher' },
  { name: 'requester-home', persona: 'lucas.mbeki', path: '/' },
  { name: 'requester-wizard', persona: 'lucas.mbeki', path: '/requests/new' },
  { name: 'manager-approvals', persona: 'amara.okafor', path: '/approvals' },
  { name: 'it-approvals', persona: 'daniel.reyes', path: '/approvals' },
  { name: 'coo-home', persona: 'nadia.frost', path: '/' },
  { name: 'coo-dashboard', persona: 'nadia.frost', path: '/dashboard' },
  { name: 'coo-delegation', persona: 'nadia.frost', path: '/delegation' },
  { name: 'finance-queue', persona: 'tom.becker', path: '/finance' },
  { name: 'admin-policies', persona: 'karim.saleh', path: '/admin' },
  { name: 'auditor-audit', persona: 'elena.petrova', path: '/audit' },
];
export const viewports = [
  { key: 'desktop', width: 1440, height: 900 },
  { key: 'mobile', width: 390, height: 844 },
];
export const themes = ['light', 'dark'];
