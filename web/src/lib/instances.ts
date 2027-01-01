import api from "./api"
import type { ApiResponse, Instance } from "./types"

/** The largest page that the API returns. */
const PAGE_SIZE = 500

/** Returns every instance that the signed-in user can see, over all pages. */
export async function fetchAllInstances(): Promise<Instance[]> {
  const all: Instance[] = []
  for (let page = 1; ; page++) {
    const res = await api.get<ApiResponse<{ instances: Instance[]; total: number }>>(`/api/instances?all=true&limit=${PAGE_SIZE}&page=${page}`)
    const data = res.data.data
    all.push(...(data?.instances ?? []))
    if (!data?.instances?.length || all.length >= data.total) return all
  }
}
