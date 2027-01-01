import { useState, type ReactNode } from "react"
import { X } from "lucide-react"
import { Card } from "../../components/ui/Card"
import { Input } from "../../components/ui/Input"
import { LoadError } from "../../components/ui/LoadError"
import type { WarmingScript } from "../../lib/types"
import { selectClass } from "./forms"

interface ListNoticeProps {
  loading: boolean
  error: string
  onRetry: () => Promise<void>
  text: string
}

/** Stands in for a list while it loads, after it failed to load or when it is empty. */
export function ListNotice({ loading, error, onRetry, text }: ListNoticeProps) {
  if (loading) return <Card className="animate-pulse"><div className="h-32 bg-bg-hover rounded" /></Card>
  if (error) return <Card><LoadError message={error} onRetry={onRetry} /></Card>
  return <Card><p className="text-cyber-green-muted text-sm text-center py-8">{text}</p></Card>
}

interface PanelProps {
  title: string
  onClose: () => void
  children: ReactNode
}

/** The panel on the right side that shows or edits one entry. */
export function SidePanel({ title, onClose, children }: PanelProps) {
  return (
    <div className="w-80 shrink-0">
      <Card>
        <div className="flex items-center justify-between mb-4">
          <h3 className="text-sm font-bold text-cyber-green-dim uppercase">{title}</h3>
          <button onClick={onClose} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer" title="Close"><X size={14} /></button>
        </div>
        {children}
      </Card>
    </div>
  )
}

/** The form above a list that creates a new entry. */
export function CreatePanel({ title, onClose, children }: PanelProps) {
  return (
    <Card className="mb-4 border-cyber-green/20">
      <div className="flex items-center justify-between mb-3">
        <h3 className="text-sm font-bold text-cyber-green-dim uppercase">{title}</h3>
        <button onClick={onClose} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer" title="Close"><X size={16} /></button>
      </div>
      <div className="space-y-3">{children}</div>
    </Card>
  )
}

export function FieldLabel({ children }: { children: ReactNode }) {
  return <label className="text-xs text-cyber-green-dim uppercase tracking-wider block mb-1.5">{children}</label>
}

export function CheckField({ checked, onChange, children }: { checked: boolean; onChange: (checked: boolean) => void; children: ReactNode }) {
  return (
    <label className="flex items-center gap-2 text-xs text-cyber-green cursor-pointer">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="accent-cyber-green" />
      {children}
    </label>
  )
}

/** Keeps the typed text, so that an unfinished number such as "0." is not replaced. Mount it again for another room. */
export function TemperatureField({ label, value, onChange }: { label: string; value: number; onChange: (temperature: number) => void }) {
  const [text, setText] = useState(String(value))
  const change = (typed: string) => {
    setText(typed)
    const temperature = parseFloat(typed)
    if (!Number.isNaN(temperature)) onChange(temperature)
  }
  return (
    <Input label={label} type="number" min={0} max={2} step={0.1} value={text}
      onChange={(e) => change(e.target.value)} onBlur={() => setText(String(value))} />
  )
}

export function ScriptSelect({ scripts, value, onChange }: { scripts: WarmingScript[]; value: number; onChange: (id: number) => void }) {
  return (
    <div>
      <FieldLabel>Script</FieldLabel>
      <select value={value} onChange={(e) => onChange(parseInt(e.target.value) || 0)} className={selectClass}>
        <option value={0}>Select script</option>
        {scripts.map(s => <option key={s.id} value={s.id}>{s.title} ({s.category})</option>)}
      </select>
    </div>
  )
}
