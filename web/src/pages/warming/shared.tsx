import { useState } from "react"
import { Input } from "../../components/ui/Input"
import { Select } from "../../components/ui/Select"
import type { WarmingScript } from "../../lib/types"

/** Keeps the typed text, so that an unfinished number such as "0." is not replaced. Mount it again for another room. */
export function TemperatureField({ value, onChange }: { value: number; onChange: (temperature: number) => void }) {
  const [text, setText] = useState(String(value))
  const change = (typed: string) => {
    setText(typed)
    const temperature = parseFloat(typed)
    if (!Number.isNaN(temperature)) onChange(temperature)
  }
  return (
    <Input label="Temperature" type="number" min={0} max={2} step={0.1} value={text}
      onChange={(e) => change(e.target.value)} onBlur={() => setText(String(value))} />
  )
}

export function ScriptSelect({ scripts, value, onChange }: { scripts: WarmingScript[]; value: number; onChange: (id: number) => void }) {
  return (
    <Select label="Script" value={value} onChange={(e) => onChange(parseInt(e.target.value) || 0)}>
      <option value={0}>Select script</option>
      {scripts.map(s => <option key={s.id} value={s.id}>{s.title} ({s.category})</option>)}
    </Select>
  )
}
