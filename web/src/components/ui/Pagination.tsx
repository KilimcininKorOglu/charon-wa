import { ChevronLeft, ChevronRight } from "lucide-react"
import { Button } from "./Button"

/** Shows nothing while there is only one page. */
export function Pagination({ page, totalPages, onPage }: { page: number; totalPages: number; onPage: (page: number) => void }) {
  if (totalPages <= 1) return null
  return (
    <nav aria-label="Pages" className="flex items-center justify-between mt-3">
      <span className="text-xs text-cyber-green-muted">Page {page} of {totalPages}</span>
      <div className="flex gap-1">
        <Button variant="ghost" size="sm" onClick={() => onPage(page - 1)} disabled={page <= 1} title="Previous page"><ChevronLeft size={14} /></Button>
        <Button variant="ghost" size="sm" onClick={() => onPage(page + 1)} disabled={page >= totalPages} title="Next page"><ChevronRight size={14} /></Button>
      </div>
    </nav>
  )
}
