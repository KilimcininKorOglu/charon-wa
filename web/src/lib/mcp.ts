import { useCallback, useEffect, useState } from "react"
import api from "./api"
import { apiFailure } from "./apiError"
import type { ApiResponse } from "./types"

export interface MCPConfig {
  user_enabled: boolean
  admin_enabled: boolean
  user_url: string
  admin_url: string
}

/** Loads the switches and addresses of the MCP servers. Every user may read them. */
export function useMCPConfig() {
  const [config, setConfig] = useState<MCPConfig | null>(null)
  const [error, setError] = useState("")

  const load = useCallback(() =>
    api.get<ApiResponse<MCPConfig>>("/api/system/mcp").then((res) => {
      setConfig(res.data.data ?? null)
      setError("")
    }, (err) => setError(apiFailure(err, "Failed to load the MCP settings").message)), [])

  useEffect(() => { load() }, [load])
  return { config, setConfig, error, load }
}
