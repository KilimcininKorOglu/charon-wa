import { useEffect, useState } from "react"
import { fetchAllInstances } from "../../lib/instances"
import type { Instance } from "../../lib/types"
import { chatKey, type LeftTab, type Recipient, type SendMode } from "./chat"
import { ChatPane } from "./ChatPane"
import { SidePanel } from "./SidePanel"
import { useChats } from "./useChats"
import { useDirectory } from "./useDirectory"

const noRecipient: Recipient = { address: "", name: "", isGroup: false }

export function MessagesPage() {
  const [sendMode, setSendMode] = useState<SendMode>("instance")
  const [senderPhone, setSenderPhone] = useState("")
  const [instances, setInstances] = useState<Instance[]>([])
  const [selectedInstance, setSelectedInstance] = useState("")
  const [recipient, setRecipient] = useState<Recipient>(noRecipient)
  const [leftTab, setLeftTab] = useState<LeftTab>("contacts")

  const sender = { mode: sendMode, instanceId: selectedInstance, phone: senderPhone }
  const senderReady = sendMode === "instance" ? !!selectedInstance : !!senderPhone
  const openChat = chatKey(recipient.address)
  const directory = useDirectory(sender)
  const { messages, unread, wsConnected, clearChats, markRead, addOwnMessage } = useChats(selectedInstance, sendMode, openChat)

  // Fetch connected instances
  useEffect(() => {
    const fetch = async () => {
      try {
        setInstances((await fetchAllInstances()).filter((i) => i.isConnected))
      } catch { /* ignore */ }
    }
    fetch()
  }, [])

  const handleModeSwitch = (mode: SendMode) => {
    setSendMode(mode)
    setRecipient(noRecipient)
    clearChats()
    directory.clearGroups()
    if (mode === "phone") {
      setSelectedInstance("")
      setLeftTab("groups")
    } else {
      setSenderPhone("")
      setLeftTab("contacts")
    }
  }

  // Another account has other chats. The choice between a person and a group stays.
  const resetChats = () => {
    clearChats()
    setRecipient((prev) => ({ ...prev, address: "", name: "" }))
  }

  const selectContact = (address: string, name: string, isGroup: boolean) => {
    setRecipient({ address, name, isGroup })
    markRead(chatKey(address))
  }

  return (
    <div className="flex gap-4 h-[calc(100vh-7rem)]">
      <SidePanel
        sender={sender}
        onModeSwitch={handleModeSwitch}
        instances={instances}
        onInstance={(id) => { setSelectedInstance(id); resetChats() }}
        onSenderPhone={(phone) => { setSenderPhone(phone); resetChats() }}
        recipient={recipient}
        onRecipient={setRecipient}
        onSelect={selectContact}
        tab={leftTab}
        onTab={setLeftTab}
        directory={directory}
        unread={unread}
        wsConnected={wsConnected}
        messageCount={messages.length}
      />
      <ChatPane
        sender={sender}
        senderReady={senderReady}
        recipient={recipient}
        messages={messages}
        openChat={openChat}
        onSent={(text) => addOwnMessage(openChat, text)}
      />
    </div>
  )
}
