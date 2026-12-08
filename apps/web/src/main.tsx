import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider } from '@tanstack/react-router'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { I18nProvider } from '@/lib/i18n'
import { ThemeProvider } from '@/lib/theme'
import { api } from '@/api'
import { router } from './router'
import './styles/index.css'

const queryClient = new QueryClient({
  defaultOptions: { queries: { staleTime: 15_000, refetchOnWindowFocus: true, retry: (n, e) => n < 2 && !(e as { status?: number }).status } },
})

/* Returning, signed-in visitors: fetch the shell, the landing screen and its data in parallel with the router start-up. */
try {
  if (localStorage.getItem('pf-authed') === '1' && !location.pathname.startsWith('/sign-in') && !location.pathname.startsWith('/demo')) {
    void import('./components/shell')
    if (location.pathname === '/') void import('./features/home')
    if (location.pathname === '/inbox') void import('./features/inbox')
    void queryClient.prefetchQuery({ queryKey: ['me'], queryFn: () => api.me().catch(() => null), staleTime: 60_000 })
    if (location.pathname === '/') void queryClient.prefetchQuery({ queryKey: ['brief'], queryFn: () => api.brief() })
  }
} catch { /* storage unavailable */ }

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <I18nProvider>
          <RouterProvider router={router} context={{ queryClient }} />
        </I18nProvider>
      </ThemeProvider>
    </QueryClientProvider>
  </StrictMode>,
)

if ('serviceWorker' in navigator && import.meta.env.PROD && import.meta.env.VITE_MOCK !== '1') {
  window.addEventListener('load', () => { void navigator.serviceWorker.register('/sw.js').catch(() => undefined) })
}
