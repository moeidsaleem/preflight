import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react'

type Theme = 'light' | 'dark'
const Ctx = createContext<{ theme: Theme; toggle: () => void } | null>(null)

const initial = (): Theme => {
  const attr = document.documentElement.dataset.theme
  if (attr === 'dark' || attr === 'light') return attr
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setTheme] = useState<Theme>(initial)
  useEffect(() => { document.documentElement.dataset.theme = theme }, [theme])
  const toggle = useCallback(() => {
    setTheme((t) => {
      const n = t === 'dark' ? 'light' : 'dark'
      try { localStorage.setItem('pf-theme', n) } catch { /* ignore */ }
      return n
    })
  }, [])
  return <Ctx.Provider value={{ theme, toggle }}>{children}</Ctx.Provider>
}
export function useTheme() {
  const c = useContext(Ctx)
  if (!c) throw new Error('ThemeProvider missing')
  return c
}
