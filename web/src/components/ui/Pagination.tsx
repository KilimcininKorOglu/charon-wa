import { useState } from "react"
import { ChevronLeft, ChevronRight } from "lucide-react"
import { Button } from "./Button"

interface PaginationProps {
  page: number
  limit: number
  /** The number of all entries. Undefined while the next page loads. */
  total: number | undefined
  onPage: (page: number) => void
}

/** Shows nothing while there is only one page. */
export function Pagination({ page, limit, total, onPage }: PaginationProps) {
  // The buttons stay during a load, because a removed button loses the keyboard focus.
  const [known, setKnown] = useState(0)
  if (total !== undefined && total !== known) setKnown(total)
  const totalPages = Math.ceil(known / limit)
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
