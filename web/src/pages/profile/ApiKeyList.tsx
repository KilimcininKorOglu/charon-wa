import { Trash2 } from "lucide-react"
import { Badge } from "../../components/ui/Badge"
import { Button } from "../../components/ui/Button"
import { LoadError } from "../../components/ui/LoadError"
import type { APIKey } from "../../lib/types"

interface ApiKeyListProps {
  keys: APIKey[]
  error: string
  onRetry: () => Promise<void>
  onDelete: (id: number) => void
}

export function ApiKeyList({ keys, error, onRetry, onDelete }: ApiKeyListProps) {
  if (error) return <LoadError message={error} onRetry={onRetry} />
  if (keys.length === 0) {
    return <p className="text-cyber-green-muted text-xs text-center py-4">No API keys. Generate one to integrate external applications.</p>
  }
  return (
    <div className="space-y-2">
      {keys.map((k) => (
        <div key={k.id} className="flex items-center justify-between gap-2 text-xs px-2 py-2 border border-border hover:bg-bg-hover transition-colors">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-cyber-green font-bold break-words min-w-0">{k.name}</span>
              <code className="text-cyber-green-muted">{k.key_prefix}...</code>
              {k.application && <Badge variant="info">{k.application}</Badge>}
            </div>
            <p className="flex flex-wrap gap-x-4 text-cyber-green-muted mt-0.5">
              <span>Created: {new Date(k.created_at).toLocaleDateString()}</span>
              {k.last_used_at && <span>Last used: {new Date(k.last_used_at).toLocaleDateString()}</span>}
            </p>
          </div>
          <Button variant="danger" size="sm" onClick={() => onDelete(k.id)} title="Delete">
            <Trash2 size={12} />
          </Button>
        </div>
      ))}
    </div>
  )
}
