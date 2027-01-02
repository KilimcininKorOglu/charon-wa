import { useCallback } from "react"
import { useSearchParams } from "react-router-dom"

/**
 * Keeps filters in the address of the page, so that they survive a reload and can be shared.
 * The setter changes all given names at once, and an empty text removes a name.
 */
export function useFilters(): [URLSearchParams, (changes: Record<string, string>) => void] {
  const [params, setParams] = useSearchParams()
  const change = useCallback((changes: Record<string, string>) => {
    setParams((prev) => {
      const next = new URLSearchParams(prev)
      for (const [name, value] of Object.entries(changes)) {
        if (value) next.set(name, value)
        else next.delete(name)
      }
      return next
    }, { replace: true })
  }, [setParams])
  return [params, change]
}

/** Reads a page number. Everything that is not one gives the first page. */
export function pageNumber(text: string | null): number {
  const page = Number(text)
  return Number.isInteger(page) && page > 0 ? page : 1
}
