const base =
  "inline-flex items-center justify-center font-mono font-medium transition-all duration-200 border cursor-pointer pointer-coarse:min-h-11 pointer-coarse:min-w-11 disabled:opacity-40 disabled:cursor-not-allowed"

const variants = {
  primary:
    "bg-cyber-green/10 text-cyber-green border-cyber-green/50 hover:bg-cyber-green/20 hover:shadow-[0_0_15px_var(--color-glow)]",
  danger:
    "bg-cyber-danger/10 text-cyber-danger border-cyber-danger/50 hover:bg-cyber-danger/20 hover:shadow-[0_0_15px_var(--color-glow-danger)]",
  ghost:
    "bg-transparent text-cyber-green-muted border-transparent hover:bg-bg-hover hover:text-cyber-green",
  outline:
    "bg-transparent text-cyber-green border-field hover:border-cyber-green hover:bg-cyber-green/5",
}

const sizes = {
  sm: "px-3 py-1.5 text-xs",
  md: "px-4 py-2 text-sm",
  lg: "px-6 py-3 text-base",
}

export type ButtonVariant = keyof typeof variants
export type ButtonSize = keyof typeof sizes

/** The look of a button, also for one that React does not draw. */
export const buttonClass = (variant: ButtonVariant, size: ButtonSize) => `${base} ${variants[variant]} ${sizes[size]}`
