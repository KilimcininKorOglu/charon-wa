import { useEffect, type ReactNode } from "react"
import { ArrowLeft, X } from "lucide-react"
import { useTakenFocus } from "../../lib/useTakenFocus"
import { Button } from "./Button"
import { Card } from "./Card"
import { IconButton } from "./IconButton"

interface DetailPanelProps {
  title: string
  onClose: () => void
  children: ReactNode
}

/**
 * Shows or edits one entry of a list. It takes the focus when it opens, because it comes
 * after the whole list, and gives it back to the row when it closes.
 */
export function DetailPanel({ title, onClose, children }: DetailPanelProps) {
  const panel = useTakenFocus<HTMLElement>()

  // On a narrow window the panel takes the place of the list, which can be scrolled far down.
  useEffect(() => {
    if (!window.matchMedia("(min-width: 80rem)").matches) panel.current?.scrollIntoView()
  }, [panel])

  return (
    <aside ref={panel} tabIndex={-1} aria-label={title} className="w-full xl:w-80 shrink-0 break-words scroll-mt-18 xl:sticky xl:top-6 xl:self-start xl:max-h-[calc(100dvh-3rem)] xl:overflow-y-auto focus:outline-none"
      onKeyDown={(e) => { if (e.key === "Escape") onClose() }}>
      {/* The name of the page is hidden together with the list. */}
      <h1 className="sr-only xl:hidden">{title}</h1>
      <Button variant="ghost" size="sm" onClick={onClose} className="mb-3 xl:hidden"><ArrowLeft size={14} className="mr-1.5" /> Back to the list</Button>
      <Card>
        <div className="flex items-center justify-between gap-2 mb-4">
          <h2 className="text-sm font-bold text-cyber-green-dim uppercase break-words min-w-0">{title}</h2>
          <IconButton onClick={onClose} title="Close" className="max-xl:hidden"><X size={14} /></IconButton>
        </div>
        {children}
      </Card>
    </aside>
  )
}

/** A list with the panel of the open entry beside it, or in its place when the window is narrow. */
export function MasterDetail({ panel, children }: { panel: ReactNode; children: ReactNode }) {
  return (
    <div className="flex gap-4">
      <div className={`flex-1 min-w-0 ${panel ? "max-xl:hidden" : ""}`}>{children}</div>
      {panel}
    </div>
  )
}
