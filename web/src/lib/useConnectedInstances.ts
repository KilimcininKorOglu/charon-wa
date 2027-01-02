import { useEffect, useState } from "react"
import toast from "react-hot-toast"
import { apiFailure } from "./apiError"
import { fetchAllInstances } from "./instances"
import type { Instance } from "./types"

/** Loads the instances that can be used now, for a selection field. */
export function useConnectedInstances(): Instance[] {
  const [instances, setInstances] = useState<Instance[]>([])
  useEffect(() => {
    const load = async () => {
      try {
        setInstances((await fetchAllInstances()).filter((i) => i.isConnected))
      } catch (err) { toast.error(apiFailure(err, "Failed to load the instances").message) }
    }
    load()
  }, [])
  return instances
}
