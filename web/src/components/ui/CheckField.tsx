import type { ReactNode } from "react"

interface CheckFieldProps {
  checked: boolean
  onChange: (checked: boolean) => void
  children: ReactNode
}

export function CheckField({ checked, onChange, children }: CheckFieldProps) {
  return (
    <label className="flex items-center gap-2 text-xs text-cyber-green cursor-pointer">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="accent-cyber-green" />
      {children}
    </label>
  )
}
