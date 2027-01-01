import { useState } from "react"
import toast from "react-hot-toast"
import api from "../../lib/api"
import { apiFailure, isInvalidPhone } from "../../lib/apiError"
import type { ApiResponse } from "../../lib/types"

interface CheckResult { isRegistered: boolean; jid: string }

/** The answer for one number and one instance, or the reason why there is none. */
interface Answer { phone: string; instanceId: string; result: CheckResult | null; error: string }

/** Asks WhatsApp through the instance whether a phone number has an account. */
export function useNumberCheck(instanceId: string) {
  const [phone, changePhone] = useState("")
  const [answer, setAnswer] = useState<Answer | null>(null)
  const [checking, setChecking] = useState(false)

  const check = async () => {
    if (!phone || !instanceId) return
    setChecking(true)
    setAnswer(null)
    try {
      const res = await api.post<ApiResponse<CheckResult>>(`/api/check/${instanceId}`, { phone })
      setAnswer({ phone, instanceId, result: res.data.data ?? null, error: "" })
    } catch (err) {
      // A rejected number is a field-level problem, so it is shown inline.
      const failure = apiFailure(err, "Check failed")
      if (isInvalidPhone(failure)) setAnswer({ phone, instanceId, result: null, error: failure.message })
      else toast.error(failure.message)
    } finally { setChecking(false) }
  }

  // An answer says nothing about another number, nor about another instance.
  const current = answer?.phone === phone && answer.instanceId === instanceId ? answer : null
  return { phone, changePhone, result: current?.result ?? null, checking, error: current?.error ?? "", check }
}

export type NumberCheck = ReturnType<typeof useNumberCheck>
