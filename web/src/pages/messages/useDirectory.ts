import { useState } from "react"
import type { Contact, Group } from "../../lib/types"
import { useAnswer, useSettled } from "../../lib/useAnswer"
import type { Sender } from "./chat"

function groupsAddress({ mode, instanceId, phone }: Sender) {
  if (instanceId) return `/api/groups/${instanceId}`
  return mode === "phone" && phone ? `/api/groups/by-number/${phone}` : ""
}

/** Loads the contacts and groups of the account that sends. */
export function useDirectory(sender: Sender) {
  const [contactSearch, setContactSearch] = useState("")
  const search = encodeURIComponent(useSettled(contactSearch))
  const contacts = useAnswer<{ contacts?: Contact[] }>(sender.instanceId && `/api/contacts/${sender.instanceId}?limit=50&search=${search}`, "Failed to load the contacts")
  const groups = useAnswer<{ groups?: Group[] }>(groupsAddress(sender), "Failed to load the groups")

  return { contactSearch, setContactSearch, contacts, groups }
}

export type Directory = ReturnType<typeof useDirectory>
