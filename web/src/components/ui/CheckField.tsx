import type { ReactNode } from "react"

interface CheckFieldProps {
  checked: boolean
  onChange: (checked: boolean) => void
  children: ReactNode
}

export function CheckField({ checked, onChange, children }: CheckFieldProps) {
  return (
    <label className="flex items-center gap-2 min-h-6 pointer-coarse:min-h-11 text-xs text-cyber-green cursor-pointer">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="accent-cyber-green w-4 h-4 shrink-0" />
      {children}
    </label>
  )
}
