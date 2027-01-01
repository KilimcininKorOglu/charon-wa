import api from "./api"
import type { ApiResponse } from "./types"

/** The largest page that the API returns. */
const PAGE_SIZE = 500

/**
 * Returns every entry of a list, over all pages.
 * @param path The address of the list, without page and limit.
 * @param key The field of the answer that holds the entries.
 */
export async function fetchAllPages<T>(path: string, key: string): Promise<T[]> {
  const all: T[] = []
  for (let page = 1; ; page++) {
    const separator = path.includes("?") ? "&" : "?"
    const res = await api.get<ApiResponse<Record<string, unknown>>>(`${path}${separator}limit=${PAGE_SIZE}&page=${page}`)
    const entries = (res.data.data?.[key] ?? []) as T[]
    all.push(...entries)
    const total = Number(res.data.data?.total ?? 0)
    if (entries.length === 0 || all.length >= total) return all
  }
}
