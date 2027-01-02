import type { ReactNode } from "react"
import { X } from "lucide-react"
import { Card } from "./Card"
import { IconButton } from "./IconButton"
import { SectionTitle } from "./PageHeader"

/** The form above a list that creates a new entry. */
export function CreatePanel({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  return (
    <Card className="mb-4 border-cyber-green/20">
      <div className="flex items-center justify-between mb-3">
        <SectionTitle>{title}</SectionTitle>
        <IconButton onClick={onClose} title="Close"><X size={16} /></IconButton>
      </div>
      <div className="space-y-3">{children}</div>
    </Card>
  )
}
