import { useCallback, useEffect, useState } from "react"
import api from "../../lib/api"
import type { ApiResponse, Contact, Group } from "../../lib/types"
import type { Sender } from "./chat"

/** Loads the contacts and groups of the account that sends. */
export function useDirectory({ mode, instanceId, phone }: Sender) {
  const [contacts, setContacts] = useState<Contact[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [contactSearch, setContactSearch] = useState("")
  const [contactsLoading, setContactsLoading] = useState(false)

  const fetchContacts = useCallback(async () => {
    if (!instanceId) return
    setContactsLoading(true)
    try {
      const res = await api.get<ApiResponse<{ contacts: Contact[]; total: number }>>(`/api/contacts/${instanceId}?limit=50&search=${encodeURIComponent(contactSearch)}`)
      if (res.data.success && res.data.data) {
        setContacts(res.data.data.contacts || [])
      }
    } catch { setContacts([]) } finally { setContactsLoading(false) }
  }, [instanceId, contactSearch])

  const fetchGroups = useCallback(async () => {
    if (!instanceId) return
    try {
      const res = await api.get<ApiResponse<{ groups: Group[]; total: number }>>(`/api/groups/${instanceId}`)
      if (res.data.success && res.data.data) {
        setGroups(res.data.data.groups || [])
      }
    } catch { setGroups([]) }
  }, [instanceId])

  const fetchGroupsByPhone = useCallback(async () => {
    if (!phone) return
    try {
      const res = await api.get<ApiResponse<{ groups: Group[]; total: number }>>(`/api/groups/by-number/${phone}`)
      if (res.data.success && res.data.data) {
        setGroups(res.data.data.groups || [])
      }
    } catch { setGroups([]) }
  }, [phone])

  useEffect(() => {
    if (instanceId) {
      fetchContacts()
      fetchGroups()
    }
  }, [instanceId, fetchContacts, fetchGroups])

  useEffect(() => {
    if (mode === "phone" && phone) {
      fetchGroupsByPhone()
    }
  }, [mode, phone, fetchGroupsByPhone])

  return { contacts, groups, contactSearch, setContactSearch, contactsLoading, clearGroups: () => setGroups([]) }
}

export type Directory = ReturnType<typeof useDirectory>
