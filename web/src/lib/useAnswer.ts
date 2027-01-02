import { useCallback, useEffect, useRef, useState } from "react"
import api from "./api"
import { apiFailure } from "./apiError"
import type { ApiResponse } from "./types"

interface Answer<T> { address: string; data: T | null; error: string }

/**
 * Loads an address, and loads it again when it changes. Nothing is loaded for an empty one.
 * An answer for an earlier address is dropped, because it can arrive last.
 * @param fallback The error to show when the server gives no reason.
 */
export function useAnswer<T>(address: string, fallback: string) {
  const [answer, setAnswer] = useState<Answer<T>>({ address: "", data: null, error: "" })
  const latest = useRef(0)

  const reload = useCallback(async () => {
    if (!address) return
    latest.current += 1
    const request = latest.current
    const store = (data: T | null, error: string) => { if (request === latest.current) setAnswer({ address, data, error }) }
    try {
      const res = await api.get<ApiResponse<T>>(address)
      store(res.data.data ?? null, "")
    } catch (err) { store(null, apiFailure(err, fallback).message) }
  }, [address, fallback])

  useEffect(() => {
    const load = async () => { await reload() }
    load()
    return () => { latest.current += 1 }
  }, [reload])

  const current = answer.address === address ? answer : null
  return { data: current?.data ?? null, error: current?.error ?? "", loading: address !== "" && !current, reload }
}

/** Returns the value after it stayed the same for a moment, so that typing sends one request. */
export function useSettled(value: string): string {
  const [settled, setSettled] = useState(value)
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), 300)
    return () => clearTimeout(timer)
  }, [value])
  return settled
}
