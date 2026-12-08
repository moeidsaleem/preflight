import { Link } from '@tanstack/react-router'
import { Button } from '@/components/ui/button'
import { EmptyState } from '@/components/ui/data'

export function RouteError({ error, reset }: { error: unknown; reset?: () => void }) {
  return (
    <div className="grid min-h-[60dvh] place-items-center bg-bg">
      <EmptyState title="Something went wrong" body={(error instanceof Error && error.message) || 'The page could not be loaded.'} action={<Button variant="secondary" onClick={() => (reset ? reset() : window.location.reload())}>Try again</Button>} />
    </div>
  )
}
export function NotFound() {
  return (
    <div className="grid min-h-[60dvh] place-items-center bg-bg">
      <EmptyState title="Page not found" body="That address does not exist." action={<Button asChild variant="secondary"><Link to="/">Back to home</Link></Button>} />
    </div>
  )
}
export function PageSpinner() {
  return <div className="p-8" role="status" aria-label="Loading"><div className="skeleton h-6 w-48" /><div className="skeleton mt-6 h-40 w-full" /></div>
}
