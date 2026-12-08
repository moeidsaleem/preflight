import { QueryClient } from '@tanstack/react-query'
import { createRootRouteWithContext, createRoute, createRouter, lazyRouteComponent, Outlet, redirect } from '@tanstack/react-router'
import { z } from 'zod'

// Zod would otherwise probe for eval support, which the app's CSP forbids and reports.
z.config({ jitless: true })
import { api } from '@/api'
import { RouteError, NotFound } from '@/components/route-states'

export interface RouterContext { queryClient: QueryClient }

const root = createRootRouteWithContext<RouterContext>()({ component: Outlet, errorComponent: RouteError, notFoundComponent: NotFound })

const signIn = createRoute({ getParentRoute: () => root, path: '/sign-in', component: lazyRouteComponent(() => import('@/features/signin')) })
const demo = createRoute({ getParentRoute: () => root, path: '/demo', component: lazyRouteComponent(() => import('@/features/demo')) })

const app = createRoute({
  getParentRoute: () => root,
  id: 'app',
  component: lazyRouteComponent(() => import('@/components/shell'), 'AppShell'),
  beforeLoad: async ({ context }) => {
    const me = await context.queryClient.ensureQueryData({
      queryKey: ['me'],
      queryFn: async () => { try { return await api.me() } catch { return null } },
      staleTime: 60_000,
    })
    if (!me) {
      try { sessionStorage.setItem('pf-next', location.pathname + location.search); localStorage.removeItem('pf-authed') } catch { /* ignore */ }
      throw redirect({ to: '/sign-in' })
    }
    try { localStorage.setItem('pf-authed', '1') } catch { /* ignore */ }
  },
})

const home = createRoute({ getParentRoute: () => app, path: '/', component: lazyRouteComponent(() => import('@/features/home')) })
const inbox = createRoute({ getParentRoute: () => app, path: '/inbox', component: lazyRouteComponent(() => import('@/features/inbox')) })
const requestsSearch = z.object({
  q: z.string().optional().catch(undefined),
  status: z.string().optional().catch(undefined),
  scope: z.enum(['mine', 'team', 'department', 'all']).optional().catch(undefined),
  project: z.string().optional().catch(undefined),
  category: z.string().optional().catch(undefined),
  site: z.string().optional().catch(undefined),
  department: z.string().optional().catch(undefined),
})
export type RequestsSearch = z.infer<typeof requestsSearch>
const requests = createRoute({ getParentRoute: () => app, path: '/requests', validateSearch: requestsSearch, component: lazyRouteComponent(() => import('@/features/requests')) })
const newRequest = createRoute({ getParentRoute: () => app, path: '/requests/new', component: lazyRouteComponent(() => import('@/features/wizard')) })
const detail = createRoute({ getParentRoute: () => app, path: '/requests/$id', component: lazyRouteComponent(() => import('@/features/detail')) })
const link = createRoute({ getParentRoute: () => app, path: '/action/$token', component: lazyRouteComponent(() => import('@/features/action-link')) })
const linkLegacy = createRoute({ getParentRoute: () => app, path: '/approve/$token', component: lazyRouteComponent(() => import('@/features/action-link')) })
const dashSearch = z.object({ group: z.enum(['department', 'project', 'trip', 'category', 'site']).optional().catch(undefined) })
export type DashSearch = z.infer<typeof dashSearch>
const dashboard = createRoute({ getParentRoute: () => app, path: '/dashboard', validateSearch: dashSearch, component: lazyRouteComponent(() => import('@/features/dashboard')) })
const finance = createRoute({ getParentRoute: () => app, path: '/finance', component: lazyRouteComponent(() => import('@/features/finance')) })
const projects = createRoute({ getParentRoute: () => app, path: '/projects', component: lazyRouteComponent(() => import('@/features/projects')) })
const projectDetail = createRoute({ getParentRoute: () => app, path: '/projects/$id', component: lazyRouteComponent(() => import('@/features/project-detail')) })
const delegation = createRoute({ getParentRoute: () => app, path: '/delegation', component: lazyRouteComponent(() => import('@/features/delegation')) })
const adminSearch = z.object({ tab: z.enum(['policy', 'categories', 'projects', 'users', 'fx', 'scim', 'notifications', 'queue']).optional().catch(undefined) })
export type AdminSearch = z.infer<typeof adminSearch>
const admin = createRoute({ getParentRoute: () => app, path: '/admin', validateSearch: adminSearch, component: lazyRouteComponent(() => import('@/features/admin')) })
const audit = createRoute({ getParentRoute: () => app, path: '/audit', component: lazyRouteComponent(() => import('@/features/audit')) })

const routeTree = root.addChildren([signIn, demo, app.addChildren([home, inbox, requests, newRequest, detail, link, linkLegacy, dashboard, finance, projects, projectDetail, delegation, admin, audit])])

export const router = createRouter({ routeTree, context: { queryClient: undefined as unknown as QueryClient }, defaultPreload: 'intent', scrollRestoration: true })

declare module '@tanstack/react-router' {
  interface Register { router: typeof router }
}
