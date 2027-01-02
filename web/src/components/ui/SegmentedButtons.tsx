import type { ReactNode } from "react"
import { labelClass } from "./fieldStyles"

interface SegmentedButtonsProps<T extends string> {
  /** Names the group for screen readers, and for everybody when showLabel is set. */
  label: string
  showLabel?: boolean
  options: readonly { value: T; label: ReactNode }[]
  value: T
  onChange: (value: T) => void
  /** Gives every button the same share of the width. */
  fill?: boolean
}

/** A choice of one of a few values, all of them visible. */
export function SegmentedButtons<T extends string>({ label, showLabel, options, value, onChange, fill }: SegmentedButtonsProps<T>) {
  return (
    <div role="group" aria-label={label} className="flex flex-col gap-1.5 min-w-0">
      {showLabel && <span aria-hidden="true" className={labelClass}>{label}</span>}
      <div className="flex flex-wrap gap-1">
        {options.map((option) => (
          <button key={option.value} type="button" aria-pressed={value === option.value} onClick={() => onChange(option.value)}
            className={`inline-flex items-center justify-center gap-1.5 px-2.5 py-1.5 text-xs font-mono border cursor-pointer transition-colors pointer-coarse:min-h-11 ${fill ? "flex-1" : ""} ${value === option.value ? "border-cyber-green bg-cyber-green/10 text-cyber-green" : "border-field text-cyber-green-muted hover:text-cyber-green"}`}>
            {option.label}
          </button>
        ))}
      </div>
    </div>
  )
}
