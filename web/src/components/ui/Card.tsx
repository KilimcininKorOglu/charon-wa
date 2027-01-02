import type { ReactNode } from "react"

const paddings = { none: "", sm: "p-3", md: "p-4" }

interface CardProps {
  children: ReactNode
  className?: string
  /** A padding class in className has no effect beside the one of the card, so set it here. */
  padding?: keyof typeof paddings
  glow?: boolean
}

export function Card({ children, className = "", padding = "md", glow }: CardProps) {
  return (
    <div
      className={`bg-bg-card border border-border ${paddings[padding]} ${glow ? "border-cyber-green/20 shadow-[0_0_15px_var(--color-glow)]" : ""} ${className}`}
    >
      {children}
    </div>
  )
}
