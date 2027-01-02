import type { ReactNode } from "react"

/** The name of the page, with its buttons as children. */
export function PageHeader({ title, icon, children }: { title: string; icon?: ReactNode; children?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 mb-6 min-h-8">
      <h1 className="text-xl font-bold text-cyber-green flex items-center gap-2">{icon}{title}</h1>
      {children && <div className="flex flex-wrap items-center gap-2">{children}</div>}
    </div>
  )
}

/** The name of one part of a page. */
export function SectionTitle({ icon, children }: { icon?: ReactNode; children: ReactNode }) {
  return (
    <h2 className="flex items-center gap-2 text-sm font-bold text-cyber-green-dim uppercase tracking-wider">{icon}{children}</h2>
  )
}
