import { useState } from "react"
import { Button } from "./Button"

interface LoadErrorProps {
  message: string
  onRetry: () => Promise<void>
}

/** Stands in for data that could not be loaded, so nobody reads it as "there is none". */
export function LoadError({ message, onRetry }: LoadErrorProps) {
  const [retrying, setRetrying] = useState(false)
  const retry = async () => {
    setRetrying(true)
    try { await onRetry() } finally { setRetrying(false) }
  }
  return (
    <div role="alert" className="flex flex-col items-center gap-3 py-8">
      <p className="text-cyber-danger text-sm text-center">{message}</p>
      <Button size="sm" variant="outline" onClick={retry} loading={retrying}>Try again</Button>
    </div>
  )
}
