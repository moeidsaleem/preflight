import { Link } from '@tanstack/react-router'

const box = 'grid min-h-[60dvh] place-items-center bg-bg px-6 text-center'
const btn = 'inline-flex h-9 items-center rounded-sm border border-line-strong bg-surface px-3.5 text-[14px] font-medium text-ink hover:bg-surface-2'

export function RouteError({ error, reset }: { error: unknown; reset?: () => void }) {
  return (
    <div className={box} role="alert">
      <div className="space-y-3">
        <h1 className="text-[22px]">Something went wrong</h1>
        <p className="max-w-sm text-[14px] text-muted">{(error instanceof Error && error.message) || 'The page could not be loaded.'}</p>
        <button className={btn} onClick={() => (reset ? reset() : window.location.reload())}>Try again</button>
      </div>
    </div>
  )
}
export function NotFound() {
  return (
    <div className={box}>
      <div className="space-y-3">
        <h1 className="text-[22px]">Page not found</h1>
        <p className="text-[14px] text-muted">That address does not exist.</p>
        <Link to="/" className={btn}>Back to home</Link>
      </div>
    </div>
  )
}
export function PageSpinner() {
  return <div className="p-8" role="status" aria-label="Loading"><div className="skeleton h-6 w-48" /><div className="skeleton mt-6 h-40 w-full" /></div>
}
