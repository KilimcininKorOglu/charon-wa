/** The look of every text field, number field and selection. */
export const fieldClass =
  "w-full bg-bg-input border border-field text-cyber-green placeholder:text-cyber-green-muted font-mono transition-colors pointer-coarse:min-h-11 focus:outline-none focus:border-cyber-green focus:ring-1 focus:ring-cyber-green disabled:opacity-40 disabled:cursor-not-allowed"

export type FieldSize = "sm" | "md"

export const fieldSizes: Record<FieldSize, string> = {
  sm: "px-2 py-1.5 text-xs",
  md: "px-3 py-2 text-sm",
}

export const labelClass = "text-xs text-cyber-green-dim uppercase tracking-wider"
