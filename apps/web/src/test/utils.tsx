import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import { MotionConfig } from 'motion/react'
import type { ReactElement } from 'react'
import { TooltipProvider } from '@/components/ui/overlay'
import { I18nProvider } from '@/lib/i18n'
import { ThemeProvider } from '@/lib/theme'

export function renderApp(ui: ReactElement) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
  return {
    qc,
    ...render(
      <QueryClientProvider client={qc}>
        <ThemeProvider>
          <I18nProvider>
            <MotionConfig reducedMotion="always"><TooltipProvider>{ui}</TooltipProvider></MotionConfig>
          </I18nProvider>
        </ThemeProvider>
      </QueryClientProvider>,
    ),
  }
}
