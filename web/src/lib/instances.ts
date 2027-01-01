import { fetchAllPages } from "./pages"
import type { Instance } from "./types"

/** Returns every instance that the signed-in user can see, over all pages. */
export function fetchAllInstances(): Promise<Instance[]> {
  return fetchAllPages<Instance>("/api/instances?all=true", "instances")
}
