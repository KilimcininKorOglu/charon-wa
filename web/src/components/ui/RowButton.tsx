import type { ReactNode } from "react"

interface RowButtonProps {
  /** True while the details of the row are open. */
  expanded: boolean
  className?: string
  children: ReactNode
}

/**
 * The name of a row, as a button. It makes the row reachable with the keyboard. It has no
 * handler of its own: put onClick on the row, because the click of the button goes up to it.
 */
export function RowButton({ expanded, className = "", children }: RowButtonProps) {
  return (
    <button type="button" aria-expanded={expanded} className={`text-left cursor-pointer text-cyber-green max-w-full pointer-coarse:min-h-11 ${className}`}>
      {children}
    </button>
  )
}
