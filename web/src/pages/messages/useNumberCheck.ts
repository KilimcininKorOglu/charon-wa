import { useState } from "react"
import toast from "react-hot-toast"
import api from "../../lib/api"
import { apiFailure, isInvalidPhone } from "../../lib/apiError"
import type { ApiResponse } from "../../lib/types"

/** Asks WhatsApp through the instance whether a phone number has an account. */
export function useNumberCheck(instanceId: string) {
  const [phone, setPhone] = useState("")
  const [result, setResult] = useState<{ isRegistered: boolean; jid: string } | null>(null)
  const [checking, setChecking] = useState(false)
  const [error, setError] = useState("")

  const changePhone = (value: string) => { setPhone(value); setError("") }

  const check = async () => {
    if (!phone || !instanceId) return
    setChecking(true)
    setResult(null)
    setError("")
    try {
      const res = await api.post<ApiResponse<{ isRegistered: boolean; jid: string }>>(`/api/check/${instanceId}`, { phone })
      if (res.data.success && res.data.data) { setResult(res.data.data) }
      else { toast.error(res.data.message) }
    } catch (err) {
      // A rejected number is a field-level problem, so it is shown inline.
      const failure = apiFailure(err, "Check failed")
      if (isInvalidPhone(failure)) setError(failure.message)
      else toast.error(failure.message)
    } finally { setChecking(false) }
  }

  return { phone, changePhone, result, checking, error, check }
}

export type NumberCheck = ReturnType<typeof useNumberCheck>
