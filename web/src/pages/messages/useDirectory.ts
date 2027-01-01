import { useEffect, useState } from "react"
import api from "../../lib/api"
import type { ApiResponse, Contact, Group } from "../../lib/types"
import type { Sender } from "./chat"

/**
 * Loads one list and loads it again when the address changes. An empty address gives an
 * empty list. An answer for an earlier address is dropped, because it can arrive last.
 */
function useList<T>(address: string, read: (data: Record<string, T[] | undefined>) => T[] | undefined) {
  const [answer, setAnswer] = useState<{ address: string; items: T[] }>({ address: "", items: [] })

  useEffect(() => {
    if (!address) return
    let current = true
    const store = (items: T[]) => { if (current) setAnswer({ address, items }) }
    api.get<ApiResponse<Record<string, T[] | undefined>>>(address).then((res) => store(read(res.data.data ?? {}) ?? []), () => store([]))
    return () => { current = false }
  }, [address, read])

  const loading = answer.address !== address
  return { items: loading ? [] : answer.items, loading: loading && address !== "" }
}

const readContacts = (data: Record<string, Contact[] | undefined>) => data.contacts
const readGroups = (data: Record<string, Group[] | undefined>) => data.groups

function groupsAddress({ mode, instanceId, phone }: Sender) {
  if (instanceId) return `/api/groups/${instanceId}`
  return mode === "phone" && phone ? `/api/groups/by-number/${phone}` : ""
}

/** Loads the contacts and groups of the account that sends. */
export function useDirectory(sender: Sender) {
  const [contactSearch, setContactSearch] = useState("")
  const contacts = useList(sender.instanceId && `/api/contacts/${sender.instanceId}?limit=50&search=${encodeURIComponent(contactSearch)}`, readContacts)
  const groups = useList(groupsAddress(sender), readGroups)

  return {
    contacts: contacts.items, contactsLoading: contacts.loading, contactSearch, setContactSearch,
    groups: groups.items, groupsLoading: groups.loading,
  }
}

export type Directory = ReturnType<typeof useDirectory>
