import { useRef, type ChangeEvent, type ReactNode } from "react"
import { Button } from "./Button"

interface FileButtonProps {
  accept?: string
  loading?: boolean
  disabled?: boolean
  onChange: (e: ChangeEvent<HTMLInputElement>) => void
  children: ReactNode
}

/** Opens the file dialog. The field itself stays hidden, and a hidden field gets no focus. */
export function FileButton({ accept, loading, disabled, onChange, children }: FileButtonProps) {
  const input = useRef<HTMLInputElement>(null)
  return (
    <>
      <Button size="sm" variant="outline" loading={loading} disabled={disabled} onClick={() => input.current?.click()}>{children}</Button>
      <input ref={input} type="file" accept={accept} onChange={onChange} className="hidden" />
    </>
  )
}
