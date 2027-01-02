import { useId, type TextareaHTMLAttributes } from "react"
import { fieldClass, fieldSizes, labelClass } from "./fieldStyles"

interface TextAreaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  label: string
}

/** className sets the height of the field. */
export function TextArea({ label, className = "", ...props }: TextAreaProps) {
  const id = useId()
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className={labelClass}>{label}</label>
      <textarea id={id} className={`${fieldClass} ${fieldSizes.sm} resize-y ${className}`} {...props} />
    </div>
  )
}
