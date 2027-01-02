import { useId, type SelectHTMLAttributes } from "react"
import { ChevronDown } from "lucide-react"
import { fieldClass, fieldSizes, labelClass, type FieldSize } from "./fieldStyles"

interface SelectProps extends Omit<SelectHTMLAttributes<HTMLSelectElement>, "size"> {
  /** Text above the field. Without it the field needs an aria-label. */
  label?: string
  size?: FieldSize
}

export function Select({ label, size = "md", className = "", children, ...props }: SelectProps) {
  const id = useId()
  return (
    <div className={`flex flex-col gap-1.5 min-w-0 ${className}`}>
      {label && <label htmlFor={id} className={labelClass}>{label}</label>}
      <div className="relative">
        {/* The padding comes as a style, because the size sets one for the same side. */}
        <select id={id} style={{ paddingRight: "1.75rem" }} className={`${fieldClass} ${fieldSizes[size]} appearance-none truncate cursor-pointer`} {...props}>
          {children}
        </select>
        <ChevronDown size={14} className="absolute right-2 top-1/2 -translate-y-1/2 text-cyber-green-muted pointer-events-none" />
      </div>
    </div>
  )
}
