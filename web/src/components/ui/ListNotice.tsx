import { Card } from "./Card"
import { LoadError } from "./LoadError"

interface ListNoticeProps {
  loading: boolean
  error: string
  onRetry: () => Promise<void>
  text: string
}

/** Stands in for a list while it loads, after it failed to load or when it is empty. */
export function ListNotice({ loading, error, onRetry, text }: ListNoticeProps) {
  if (loading) return <Card className="animate-pulse"><div className="h-32 bg-bg-hover rounded" /></Card>
  if (error) return <Card><LoadError message={error} onRetry={onRetry} /></Card>
  return <Card><p className="text-cyber-green-muted text-sm text-center py-8">{text}</p></Card>
}
