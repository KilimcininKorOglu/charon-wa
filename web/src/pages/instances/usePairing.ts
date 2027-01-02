import { useEffect, useState } from "react"
import toast from "react-hot-toast"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import type { WsEvent } from "../../lib/types"
import { globalWs } from "../../lib/ws"

/** WhatsApp accepts a code for at most 60 seconds. The rest is time for the next one to arrive. */
const QR_LIFETIME_MS = 65_000

/** Tells the user how the pairing ended. Returns false for an event that does not end it. */
function reportEnd(event: string, instanceId: string, error: string): boolean {
  switch (event) {
    case "QR_SUCCESS": toast.success(`Instance ${instanceId} connected`); return true
    case "QR_TIMEOUT": toast.error("The QR code expired. Create a new one."); return true
    case "INSTANCE_ERROR": toast.error(`Pairing failed: ${error}`); return true
    case "QR_CANCELLED": return true
    default: return false
  }
}

/** Starts the pairing of one instance at a time and follows its QR codes. */
export function usePairing() {
  const [scanningId, setScanningId] = useState("")
  const [qr, setQr] = useState("")

  const stop = () => { setQr(""); setScanningId("") }

  useEffect(() => {
    if (!scanningId) return
    const handler = (event: WsEvent) => {
      const data = event.data as Record<string, string>
      if (data.instance_id !== scanningId) return
      if (event.event === "QR_GENERATED") setQr(data.qr_data)
      else if (reportEnd(event.event, scanningId, data.error)) stop()
    }
    globalWs.on("*", handler)
    return () => globalWs.off("*", handler)
  }, [scanningId])

  // A running pairing renews its code in time. Without a new one it has ended, and the
  // event that says so was lost.
  useEffect(() => {
    if (!scanningId) return
    const timer = setTimeout(() => {
      stop()
      toast.error("The QR code expired. Create a new one.")
    }, QR_LIFETIME_MS)
    return () => clearTimeout(timer)
  }, [scanningId, qr])

  const start = async (instanceId: string) => {
    // The button stays enabled, because a disabled one loses the keyboard focus.
    if (instanceId === scanningId) return
    setScanningId(instanceId)
    setQr("")
    try { await api.get(`/api/qr/${instanceId}`) } catch (err) { toast.error(apiFailure(err, "Failed to start QR scan").message); setScanningId("") }
  }

  const cancel = () => {
    api.delete(`/api/qr-cancel/${scanningId}`).catch(() => { /* the code expires by itself */ })
    stop()
  }

  return { scanningId, qr, start, cancel }
}

export type Pairing = ReturnType<typeof usePairing>
