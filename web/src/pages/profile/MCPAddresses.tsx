import { CopyAddress } from "../../components/ui/CopyAddress"
import { LoadError } from "../../components/ui/LoadError"
import { useMCPConfig } from "../../lib/mcp"

/** Shows where an AI app connects with one of the API keys. Without a server it shows nothing. */
export function MCPAddresses({ isAdmin }: { isAdmin: boolean }) {
  const { config, error, load } = useMCPConfig()
  if (error) return <LoadError message={error} onRetry={load} />
  const showAdmin = isAdmin && config?.admin_enabled
  if (!config || (!config.user_enabled && !showAdmin)) return null
  return (
    <div className="mt-6 space-y-3">
      {config.user_enabled && <CopyAddress label="Address for AI Apps (MCP)" url={config.user_url} />}
      {showAdmin && <CopyAddress label="Address for AI Apps, Admin Tools (MCP)" url={config.admin_url} />}
    </div>
  )
}
