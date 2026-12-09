import { Sparkles } from 'lucide-react'

/** Shown where a reading was refused by a daily cap. Same warn wash as the reading flags; the server's sentence is the copy. */
export function AiCapNotice({ title, detail, resetsAt }: { title: string; detail: string; resetsAt?: string }) {
  return (
    <div role="status" data-testid="ai-cap-notice" className="space-y-1 rounded-sm border border-warn/40 bg-warn-wash px-3 py-2 text-start text-[13px] text-warn">
      <p className="flex items-center gap-2 font-medium"><Sparkles size={14} />{title}</p>
      <p>{detail}</p>
      {resetsAt && <p className="sr-only">Resets {resetsAt}</p>}
    </div>
  )
}
