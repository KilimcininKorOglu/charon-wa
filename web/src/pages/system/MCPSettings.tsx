import { useState, type FormEvent } from "react"
import { Plug } from "lucide-react"
import toast from "react-hot-toast"
import { Button } from "../../components/ui/Button"
import { Card } from "../../components/ui/Card"
import { CheckField } from "../../components/ui/CheckField"
import { CopyAddress } from "../../components/ui/CopyAddress"
import { LoadError } from "../../components/ui/LoadError"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import { useMCPConfig, type MCPConfig } from "../../lib/mcp"
import type { ApiResponse } from "../../lib/types"

/** The switches of the two MCP servers. Only an admin may save them. */
export function MCPSettings() {
  const { config, setConfig, error, load } = useMCPConfig()
  const [saving, setSaving] = useState(false)

  const save = async (e: FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      const res = await api.post<ApiResponse<MCPConfig>>("/api/system/mcp", config)
      if (res.data.data) setConfig(res.data.data)
      toast.success(res.data.message)
    } catch (err) {
      toast.error(apiFailure(err, "Failed to save the MCP settings").message)
    } finally { setSaving(false) }
  }

  if (error) return <Card className="mt-6"><LoadError message={error} onRetry={load} /></Card>
  if (!config) return <Card className="mt-6 animate-pulse"><div className="h-40 bg-bg-hover rounded" /></Card>

  return (
    <form onSubmit={save} className="mt-6">
      <Card className="mb-6 space-y-5">
        <div className="flex items-center gap-2">
          <Plug size={16} className="text-cyber-green-dim" />
          <h3 className="text-sm font-bold text-cyber-green-dim uppercase tracking-wider">AI Access (MCP)</h3>
        </div>
        <div className="space-y-3">
          <CheckField checked={config.user_enabled} onChange={(user_enabled) => setConfig({ ...config, user_enabled })}>
            Let users connect AI apps to their WhatsApp accounts, messages and warming
          </CheckField>
          {config.user_enabled && <CopyAddress label="User Server Address" url={config.user_url} />}
        </div>
        <div className="space-y-3">
          <CheckField checked={config.admin_enabled} onChange={(admin_enabled) => setConfig({ ...config, admin_enabled })}>
            Let admins connect AI apps to users, files and system settings
          </CheckField>
          {config.admin_enabled && <CopyAddress label="Admin Server Address" url={config.admin_url} />}
        </div>
        {(config.user_enabled || config.admin_enabled) && (
          <p className="text-xs text-cyber-warning">
            A connected AI app can send messages and delete data with the rights of its API key.
          </p>
        )}
      </Card>
      <Button type="submit" loading={saving} size="lg">Save MCP Settings</Button>
    </form>
  )
}
