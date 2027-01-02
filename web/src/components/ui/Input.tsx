import { useId, type InputHTMLAttributes } from "react"
import { fieldClass, fieldSizes, labelClass, type FieldSize } from "./fieldStyles"

interface InputProps extends Omit<InputHTMLAttributes<HTMLInputElement>, "size"> {
  /** Text above the field. Without it the field needs an aria-label. */
  label?: string
  size?: FieldSize
}

export function Input({ label, size = "md", className = "", ...props }: InputProps) {
  const id = useId()
  return (
    <div className={`flex flex-col gap-1.5 min-w-0 ${className}`}>
      {label && <label htmlFor={id} className={labelClass}>{label}</label>}
      <input id={id} className={`${fieldClass} ${fieldSizes[size]}`} {...props} />
    </div>
  )
}
