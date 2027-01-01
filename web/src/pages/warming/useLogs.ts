import { useCallback, useState } from "react"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import type { ApiResponse, WarmingLog } from "../../lib/types"

/** Holds the logs of one room and the entry that is open. */
export function useLogs() {
  const [logs, setLogs] = useState<WarmingLog[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")
  const [roomId, setRoomId] = useState("")
  const [status, setStatus] = useState("")
  const [selectedLog, setSelectedLog] = useState<WarmingLog | null>(null)
  const [detail, setDetail] = useState<WarmingLog | null>(null)
  const [loadingDetail, setLoadingDetail] = useState(false)

  const fetchLogs = useCallback(async () => {
    if (!roomId) return
    setLoading(true)
    try {
      const params = `roomId=${roomId}&status=${status}&limit=50`
      const res = await api.get<ApiResponse<{ logs: WarmingLog[]; total: number } | WarmingLog[]>>(`/api/warming/logs?${params}`)
      if (res.data.success && res.data.data) {
        const d = res.data.data
        setLogs(Array.isArray(d) ? d : d.logs || [])
      }
      setError("")
    } catch (err) { setError(apiFailure(err, "Failed to load the logs").message) } finally { setLoading(false) }
  }, [roomId, status])

  const selectLog = async (log: WarmingLog) => {
    setSelectedLog(log)
    setLoadingDetail(true)
    try {
      const res = await api.get<ApiResponse<WarmingLog>>(`/api/warming/logs/${log.id}`)
      if (res.data.success && res.data.data) setDetail(res.data.data)
      else setDetail(log)
    } catch { setDetail(log) } finally { setLoadingDetail(false) }
  }

  return {
    logs, loading, error, fetchLogs,
    roomId, setRoomId, status, setStatus,
    selectedLog, selectLog, closeLog: () => { setSelectedLog(null); setDetail(null) },
    detail, loadingDetail,
  }
}

export type Logs = ReturnType<typeof useLogs>
