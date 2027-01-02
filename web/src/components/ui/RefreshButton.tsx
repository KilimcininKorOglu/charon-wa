import { useState } from "react"
import { RefreshCw } from "lucide-react"
import { Button } from "./Button"

/** Loads the data of a page again and turns until the answer is there. */
export function RefreshButton({ onRefresh }: { onRefresh: () => Promise<void> }) {
  const [refreshing, setRefreshing] = useState(false)
  const refresh = async () => {
    setRefreshing(true)
    try { await onRefresh() } finally { setRefreshing(false) }
  }
  return (
    <Button variant="ghost" size="sm" onClick={refresh} disabled={refreshing}>
      <RefreshCw size={14} className={`mr-1.5 ${refreshing ? "animate-spin" : ""}`} /> Refresh
    </Button>
  )
}
