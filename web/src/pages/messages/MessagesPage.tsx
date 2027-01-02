import { useState } from "react"
import { useConnectedInstances } from "../../lib/useConnectedInstances"
import { chatKey, type LeftTab, type Recipient, type SendMode } from "./chat"
import { ChatPane } from "./ChatPane"
import { SidePanel } from "./SidePanel"
import { useChats } from "./useChats"
import { useDirectory } from "./useDirectory"

const noRecipient: Recipient = { address: "", name: "", isGroup: false }

export function MessagesPage() {
  const [sendMode, setSendMode] = useState<SendMode>("instance")
  const [senderPhone, setSenderPhone] = useState("")
  const instances = useConnectedInstances()
  const [selectedInstance, setSelectedInstance] = useState("")
  const [recipient, setRecipient] = useState<Recipient>(noRecipient)
  const [leftTab, setLeftTab] = useState<LeftTab>("contacts")
  /** A narrow window has room for one side only. */
  const [showChat, setShowChat] = useState(false)

  const sender = { mode: sendMode, instanceId: selectedInstance, phone: senderPhone }
  const senderReady = sendMode === "instance" ? !!selectedInstance : !!senderPhone
  const openChat = chatKey(recipient.address)
  const directory = useDirectory(sender)
  const { messages, unread, wsConnected, clearChats, markRead, addOwnMessage } = useChats(selectedInstance, sendMode, openChat)

  const handleModeSwitch = (mode: SendMode) => {
    setSendMode(mode)
    setRecipient(noRecipient)
    clearChats()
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
    setShowChat(true)
  }

  return (
    <div className="flex gap-4 h-[calc(100dvh-5.5rem)] lg:h-[calc(100dvh-3rem)]">
      <div className={`w-full lg:w-72 shrink-0 min-h-0 ${showChat ? "max-lg:hidden" : ""}`}>
        <SidePanel
          sender={sender}
          onModeSwitch={handleModeSwitch}
          instances={instances}
          onInstance={(id) => { setSelectedInstance(id); resetChats() }}
          onSenderPhone={(phone) => { setSenderPhone(phone); resetChats() }}
          recipient={recipient}
          onRecipient={setRecipient}
          onSelect={selectContact}
          onOpenChat={() => setShowChat(true)}
          tab={leftTab}
          onTab={setLeftTab}
          directory={directory}
          unread={unread}
          wsConnected={wsConnected}
          messageCount={messages.length}
        />
      </div>
      <div className={`flex-1 min-w-0 ${showChat ? "" : "max-lg:hidden"}`}>
        <ChatPane
          sender={sender}
          senderReady={senderReady}
          recipient={recipient}
          messages={messages}
          openChat={openChat}
          onBack={() => setShowChat(false)}
          onSent={(text) => addOwnMessage(openChat, text)}
        />
      </div>
    </div>
  )
}
