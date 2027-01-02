import type { ButtonHTMLAttributes, ReactNode } from "react"

interface IconButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  /** The name of the button, shown as a tooltip and read by screen readers. */
  title: string
  tone?: "default" | "danger"
  children: ReactNode
}

/** A button without a border that shows only an icon. A finger gets a larger area than a mouse. */
export function IconButton({ tone = "default", className = "", children, ...props }: IconButtonProps) {
  const color = tone === "danger" ? "text-cyber-danger hover:bg-cyber-danger/10" : "text-cyber-green-muted hover:text-cyber-green hover:bg-bg-hover"
  return (
    <button type="button"
      className={`inline-flex items-center justify-center shrink-0 w-7 h-7 pointer-coarse:w-11 pointer-coarse:h-11 cursor-pointer transition-colors disabled:opacity-40 disabled:cursor-not-allowed ${color} ${className}`}
      {...props}>
      {children}
    </button>
  )
}
