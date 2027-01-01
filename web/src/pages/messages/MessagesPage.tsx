import { useEffect, useState, useRef, useCallback } from "react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Input } from "../../components/ui/Input"
import { Badge } from "../../components/ui/Badge"
import { PhoneInput } from "../../components/ui/PhoneInput"
import {
  Send,
  Paperclip,
  Smartphone,
  Phone,
  ChevronDown,
  Users as UsersIcon,
  User as UserIcon,
  Search,
  CheckCircle,
  Link2,
  X,
  Image,
} from "lucide-react"
import api from "../../lib/api"
import { apiFailure, isInvalidPhone } from "../../lib/apiError"
import { fetchAllInstances } from "../../lib/instances"
import { formatPhoneDisplay } from "../../lib/phone"
import type { ApiResponse, Instance, Contact, Group, WsEvent } from "../../lib/types"
import toast from "react-hot-toast"

interface ChatMessage {
  id: string
  /** The chat that holds the message, as chatKey() gives it. */
  chat: string
  from: string
  message: string
  fromMe: boolean
  timestamp: number
  pushName?: string
}

type LeftTab = "contacts" | "groups" | "check" | "manual"
type SendMode = "instance" | "phone"

/** Gives a phone number and its WhatsApp address the same key. Other addresses, such as a group, stay as they are. */
function chatKey(address: string): string {
  return /@(?!s\.whatsapp\.net)/.test(address) ? address : address.split("@")[0].replace(/\D/g, "")
}

function UnreadBadge({ count }: { count?: number }) {
  return count ? <span className="ml-auto shrink-0" title={`${count} unread`}><Badge variant="success">{count}</Badge></span> : null
}

export function MessagesPage() {
  const [sendMode, setSendMode] = useState<SendMode>("instance")
  const [senderPhone, setSenderPhone] = useState("")
  const [instances, setInstances] = useState<Instance[]>([])
  const [selectedInstance, setSelectedInstance] = useState("")
  const [recipient, setRecipient] = useState("")
  const [recipientName, setRecipientName] = useState("")
  const [isGroup, setIsGroup] = useState(false)
  const [message, setMessage] = useState("")
  const [sending, setSending] = useState(false)
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [unread, setUnread] = useState<Record<string, number>>({})
  const openChat = chatKey(recipient)
  const openChatRef = useRef(openChat)
  const chatMessages = messages.filter((m) => m.chat === openChat)
  const [wsConnected, setWsConnected] = useState(false)
  const chatEndRef = useRef<HTMLDivElement>(null)
  const wsRef = useRef<WebSocket | null>(null)

  // Left panel
  const [leftTab, setLeftTab] = useState<LeftTab>("contacts")
  const [contacts, setContacts] = useState<Contact[]>([])
  const [groups, setGroups] = useState<Group[]>([])
  const [contactSearch, setContactSearch] = useState("")
  const [contactsLoading, setContactsLoading] = useState(false)

  // Number check
  const [checkPhone, setCheckPhone] = useState("")
  const [checkResult, setCheckResult] = useState<{ isRegistered: boolean; jid: string } | null>(null)
  const [checking, setChecking] = useState(false)
  const [checkError, setCheckError] = useState("")

  // Media
  const [showMediaForm, setShowMediaForm] = useState(false)
  const [mediaUrl, setMediaUrl] = useState("")
  const [mediaCaption, setMediaCaption] = useState("")
  const [sendingMedia, setSendingMedia] = useState(false)

  // Fetch connected instances
  useEffect(() => {
    const fetch = async () => {
      try {
        setInstances((await fetchAllInstances()).filter((i) => i.isConnected))
      } catch { /* ignore */ }
    }
    fetch()
  }, [])

  // Fetch contacts when instance changes
  const fetchContacts = useCallback(async () => {
    if (!selectedInstance) return
    setContactsLoading(true)
    try {
      const res = await api.get<ApiResponse<{ contacts: Contact[]; total: number }>>(`/api/contacts/${selectedInstance}?limit=50&search=${contactSearch}`)
      if (res.data.success && res.data.data) {
        setContacts(res.data.data.contacts || [])
      }
    } catch { setContacts([]) } finally { setContactsLoading(false) }
  }, [selectedInstance, contactSearch])

  const fetchGroups = useCallback(async () => {
    if (!selectedInstance) return
    try {
      const res = await api.get<ApiResponse<{ groups: Group[]; total: number }>>(`/api/groups/${selectedInstance}`)
      if (res.data.success && res.data.data) {
        setGroups(res.data.data.groups || [])
      }
    } catch { setGroups([]) }
  }, [selectedInstance])

  const fetchGroupsByPhone = useCallback(async () => {
    if (!senderPhone) return
    try {
      const res = await api.get<ApiResponse<{ groups: Group[]; total: number }>>(`/api/groups/by-number/${encodeURIComponent(senderPhone)}`)
      if (res.data.success && res.data.data) {
        setGroups(res.data.data.groups || [])
      }
    } catch { setGroups([]) }
  }, [senderPhone])

  useEffect(() => {
    if (selectedInstance) {
      fetchContacts()
      fetchGroups()
    }
  }, [selectedInstance, fetchContacts, fetchGroups])

  useEffect(() => {
    if (sendMode === "phone" && senderPhone) {
      fetchGroupsByPhone()
    }
  }, [sendMode, senderPhone, fetchGroupsByPhone])

  // WebSocket for incoming messages (instance mode only)
  useEffect(() => {
    if (!selectedInstance || sendMode !== "instance") return
    let wsInstance: WebSocket | null = null

    const proto = window.location.protocol === "https:" ? "wss:" : "ws:"
    const wsUrl = `${proto}//${window.location.host}/api/listen/${selectedInstance}`
    wsInstance = new WebSocket(wsUrl)
    wsRef.current = wsInstance
    wsInstance.onopen = () => setWsConnected(true)
    wsInstance.onclose = () => setWsConnected(false)
    wsInstance.onerror = () => setWsConnected(false)
    wsInstance.onmessage = (event) => {
      try {
        const wsEvent: WsEvent = JSON.parse(event.data)
        if (wsEvent.event === "incoming_message") {
          const data = wsEvent.data as Record<string, unknown>
          const chat = chatKey(data.chat as string)
          if (chat !== openChatRef.current) setUnread((prev) => ({ ...prev, [chat]: (prev[chat] ?? 0) + 1 }))
          setMessages((prev) => [...prev, {
            id: (data.message_id as string) || crypto.randomUUID(),
            chat,
            from: data.from as string,
            message: data.message as string,
            fromMe: data.from_me as boolean,
            timestamp: data.timestamp as number,
            pushName: data.push_name as string,
          }])
        }
      } catch { /* ignore */ }
    }

    return () => { wsInstance?.close(); wsRef.current = null; setWsConnected(false) }
  }, [selectedInstance, sendMode])

  useEffect(() => { chatEndRef.current?.scrollIntoView({ behavior: "smooth" }) }, [messages, openChat])

  // The socket handler outlives a change of the chat, so it reads the ref.
  useEffect(() => { openChatRef.current = openChat }, [openChat])

  const clearChats = () => { setMessages([]); setUnread({}) }

  const handleModeSwitch = (mode: SendMode) => {
    setSendMode(mode)
    setRecipient("")
    setRecipientName("")
    setIsGroup(false)
    clearChats()
    setGroups([])
    if (mode === "phone") {
      setSelectedInstance("")
      setLeftTab("groups")
    } else {
      setSenderPhone("")
      setLeftTab("contacts")
    }
  }

  const senderReady = sendMode === "instance" ? !!selectedInstance : !!senderPhone

  const selectContact = (phone: string, name: string, group: boolean) => {
    setRecipient(phone)
    setRecipientName(name)
    setIsGroup(group)
    setUnread((prev) => ({ ...prev, [chatKey(phone)]: 0 }))
  }

  const handleSend = useCallback(async () => {
    if (!message.trim() || !senderReady || !recipient.trim()) return
    setSending(true)
    try {
      const endpoint = sendMode === "phone"
        ? (isGroup ? `/api/send-group/by-number/${encodeURIComponent(senderPhone)}` : `/api/by-number/${encodeURIComponent(senderPhone)}`)
        : (isGroup ? `/api/send-group/${selectedInstance}` : `/api/send/${selectedInstance}`)
      const body = isGroup ? { groupJid: recipient, message } : { to: recipient, message }
      const res = await api.post<ApiResponse>(endpoint, body)
      if (res.data.success) {
        setMessages((prev) => [...prev, {
          id: crypto.randomUUID(), chat: openChat, from: "me",message, fromMe: true, timestamp: Math.floor(Date.now() / 1000),
        }])
        setMessage("")
      } else { toast.error(res.data.message) }
    } catch (err) { toast.error(apiFailure(err, "Failed to send message").message) } finally { setSending(false) }
  }, [message, senderReady, recipient, openChat, isGroup, sendMode, senderPhone, selectedInstance])

  const handleSendMedia = async () => {
    if (!mediaUrl || !senderReady || !recipient) return
    setSendingMedia(true)
    try {
      const endpoint = sendMode === "phone"
        ? (isGroup ? `/api/send-group/by-number/${encodeURIComponent(senderPhone)}/media-url` : `/api/by-number/${encodeURIComponent(senderPhone)}/media-url`)
        : (isGroup ? `/api/send-group/${selectedInstance}/media-url` : `/api/send/${selectedInstance}/media-url`)
      const body = isGroup
        ? { groupJid: recipient, mediaUrl, caption: mediaCaption || undefined }
        : { to: recipient, mediaUrl, caption: mediaCaption || undefined }
      const res = await api.post<ApiResponse>(endpoint, body)
      if (res.data.success) {
        toast.success("Media sent")
        setMessages((prev) => [...prev, {
          id: crypto.randomUUID(), chat: openChat, from: "me",message: `[Media] ${mediaCaption || mediaUrl}`, fromMe: true, timestamp: Math.floor(Date.now() / 1000),
        }])
        setShowMediaForm(false)
        setMediaUrl("")
        setMediaCaption("")
      } else { toast.error(res.data.message) }
    } catch (err) { toast.error(apiFailure(err, "Failed to send media").message) } finally { setSendingMedia(false) }
  }

  const handleSendMediaFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file || !senderReady || !recipient) return
    setSendingMedia(true)
    const formData = new FormData()
    formData.append("file", file)
    formData.append(isGroup ? "groupJid" : "to", recipient)
    try {
      const endpoint = sendMode === "phone"
        ? (isGroup ? `/api/send-group/by-number/${encodeURIComponent(senderPhone)}/media` : `/api/by-number/${encodeURIComponent(senderPhone)}/media-file`)
        : (isGroup ? `/api/send-group/${selectedInstance}/media` : `/api/send/${selectedInstance}/media`)
      const res = await api.post<ApiResponse>(endpoint, formData, { headers: { "Content-Type": "multipart/form-data" } })
      if (res.data.success) {
        toast.success("Media sent")
        setMessages((prev) => [...prev, {
          id: crypto.randomUUID(), chat: openChat, from: "me",message: `[File] ${file.name}`, fromMe: true, timestamp: Math.floor(Date.now() / 1000),
        }])
      } else { toast.error(res.data.message) }
    } catch (err) { toast.error(apiFailure(err, "Failed to send media").message) } finally { setSendingMedia(false); e.target.value = "" }
  }

  const handleCheckNumber = async () => {
    if (!checkPhone || !selectedInstance) return
    setChecking(true)
    setCheckResult(null)
    setCheckError("")
    try {
      const res = await api.post<ApiResponse<{ isRegistered: boolean; jid: string }>>(`/api/check/${selectedInstance}`, { phone: checkPhone })
      if (res.data.success && res.data.data) { setCheckResult(res.data.data) }
      else { toast.error(res.data.message) }
    } catch (err) {
      // A rejected number is a field-level problem, so it is shown inline.
      const failure = apiFailure(err, "Check failed")
      if (isInvalidPhone(failure)) setCheckError(failure.message)
      else toast.error(failure.message)
    } finally { setChecking(false) }
  }

  const tabClass = (t: LeftTab) =>
    `flex-1 py-1.5 text-[10px] text-center cursor-pointer transition-colors ${leftTab === t ? "text-cyber-green border-b border-cyber-green" : "text-cyber-green-muted border-b border-transparent hover:text-cyber-green"}`

  return (
    <div className="flex gap-4 h-[calc(100vh-7rem)]">
      {/* Left Panel */}
      <div className="w-72 shrink-0 flex flex-col gap-3">
        <h2 className="text-xl font-bold text-cyber-green">Messages</h2>

        {/* Send Mode Toggle */}
        <div className="flex border border-border">
          <button onClick={() => handleModeSwitch("instance")}
            className={`flex-1 py-1.5 text-[10px] text-center cursor-pointer transition-colors flex items-center justify-center gap-1 ${sendMode === "instance" ? "text-cyber-green bg-cyber-green/10 border-b-2 border-cyber-green" : "text-cyber-green-muted hover:text-cyber-green"}`}>
            <Smartphone size={10} /> By Instance
          </button>
          <button onClick={() => handleModeSwitch("phone")}
            className={`flex-1 py-1.5 text-[10px] text-center cursor-pointer transition-colors flex items-center justify-center gap-1 ${sendMode === "phone" ? "text-cyber-green bg-cyber-green/10 border-b-2 border-cyber-green" : "text-cyber-green-muted hover:text-cyber-green"}`}>
            <Phone size={10} /> By Phone
          </button>
        </div>

        {/* Instance Selector (instance mode) */}
        {sendMode === "instance" && (
          <Card className="p-3">
            <label className="text-[10px] text-cyber-green-dim uppercase tracking-wider block mb-1.5">
              <Smartphone size={10} className="inline mr-1" /> Instance
            </label>
            <div className="relative">
              <select value={selectedInstance} onChange={(e) => { setSelectedInstance(e.target.value); clearChats(); setRecipient(""); setRecipientName("") }}
                className="w-full bg-bg-input border border-border text-cyber-green px-2 py-1.5 text-xs font-mono focus:outline-none focus:border-cyber-green/50 appearance-none cursor-pointer">
                <option value="">Select instance</option>
                {instances.map((inst) => <option key={inst.instanceId} value={inst.instanceId}>{inst.instanceId} {inst.phoneNumber ? `(${formatPhoneDisplay(inst.phoneNumber)})` : ""}</option>)}
              </select>
              <ChevronDown size={12} className="absolute right-2 top-1/2 -translate-y-1/2 text-cyber-green-muted pointer-events-none" />
            </div>
          </Card>
        )}

        {/* Phone Number Input (phone mode) */}
        {sendMode === "phone" && (
          <Card className="p-3">
            <label className="text-[10px] text-cyber-green-dim uppercase tracking-wider block mb-1.5">
              <Phone size={10} className="inline mr-1" /> Sender Phone Number
            </label>
            <PhoneInput size="sm" value={senderPhone}
              onChange={(value) => { setSenderPhone(value); clearChats(); setRecipient(""); setRecipientName("") }} />
          </Card>
        )}

        {/* Current Recipient */}
        {recipient && (
          <Card className="p-3 border-cyber-green/20">
            <div className="flex items-center justify-between">
              <div>
                <p className="text-xs text-cyber-green font-bold">{recipientName || recipient}</p>
                <p className="text-[10px] text-cyber-green-muted">{isGroup ? "Group" : "Contact"}</p>
              </div>
              <button onClick={() => { setRecipient(""); setRecipientName(""); setIsGroup(false) }} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer"><X size={12} /></button>
            </div>
          </Card>
        )}

        {/* Tabs (instance mode only) */}
        {sendMode === "instance" && selectedInstance && (
          <>
            <div className="flex border-b border-border">
              <button onClick={() => setLeftTab("contacts")} className={tabClass("contacts")}><UserIcon size={10} className="inline mr-0.5" /> Contacts</button>
              <button onClick={() => setLeftTab("groups")} className={tabClass("groups")}><UsersIcon size={10} className="inline mr-0.5" /> Groups</button>
              <button onClick={() => setLeftTab("check")} className={tabClass("check")}><CheckCircle size={10} className="inline mr-0.5" /> Check</button>
            </div>

            {/* Contacts Tab */}
            {leftTab === "contacts" && (
              <div className="flex-1 overflow-y-auto">
                <div className="relative mb-2">
                  <Search size={12} className="absolute left-2 top-1/2 -translate-y-1/2 text-cyber-green-muted" />
                  <input value={contactSearch} onChange={(e) => setContactSearch(e.target.value)}
                    placeholder="Search contacts..." className="w-full bg-bg-input border border-border text-cyber-green pl-7 pr-2 py-1.5 text-xs font-mono focus:outline-none focus:border-cyber-green/50" />
                </div>
                {contactsLoading ? <p className="text-cyber-green-muted text-xs p-2">Loading...</p> :
                  contacts.length === 0 ? <p className="text-cyber-green-muted text-xs p-2">No contacts found</p> :
                    contacts.filter(c => !c.isGroup).map((c) => (
                      <button key={c.jid} onClick={() => selectContact(c.phoneNumber || c.jid, c.name || c.phoneNumber, false)}
                        className={`w-full text-left px-2 py-1.5 text-xs hover:bg-bg-hover transition-colors cursor-pointer flex items-center gap-2 ${recipient === (c.phoneNumber || c.jid) ? "bg-cyber-green/5 border-l-2 border-cyber-green" : "border-l-2 border-transparent"}`}>
                        <UserIcon size={12} className="text-cyber-green-muted shrink-0" />
                        <div className="min-w-0">
                          <p className="text-cyber-green truncate">{c.name || c.phoneNumber}</p>
                          <p className="text-[10px] text-cyber-green-muted" title={c.phoneNumber}>{formatPhoneDisplay(c.phoneNumber)}</p>
                        </div>
                        <UnreadBadge count={unread[chatKey(c.phoneNumber || c.jid)]} />
                      </button>
                    ))}
              </div>
            )}

            {/* Groups Tab */}
            {leftTab === "groups" && (
              <div className="flex-1 overflow-y-auto">
                {groups.length === 0 ? <p className="text-cyber-green-muted text-xs p-2">No groups found</p> :
                  groups.map((g) => (
                    <button key={g.jid} onClick={() => selectContact(g.jid, g.name, true)}
                      className={`w-full text-left px-2 py-1.5 text-xs hover:bg-bg-hover transition-colors cursor-pointer flex items-center gap-2 ${recipient === g.jid ? "bg-cyber-green/5 border-l-2 border-cyber-green" : "border-l-2 border-transparent"}`}>
                      <UsersIcon size={12} className="text-cyber-green-muted shrink-0" />
                      <div className="min-w-0">
                        <p className="text-cyber-green truncate">{g.name}</p>
                        <p className="text-[10px] text-cyber-green-muted">{g.participants} members</p>
                      </div>
                      <UnreadBadge count={unread[g.jid]} />
                    </button>
                  ))}
              </div>
            )}

            {/* Check Tab */}
            {leftTab === "check" && (
              <div className="space-y-2 p-1">
                <div className="flex gap-1.5 items-start">
                  <PhoneInput size="sm" className="flex-1 min-w-0" value={checkPhone} error={checkError}
                    onChange={(value) => { setCheckPhone(value); setCheckError("") }} />
                  <Button size="sm" onClick={handleCheckNumber} loading={checking} disabled={!checkPhone}><CheckCircle size={12} /></Button>
                </div>
                {checkResult && (
                  <Card className={`p-2 ${checkResult.isRegistered ? "border-cyber-green/30" : "border-cyber-danger/30"}`}>
                    <Badge variant={checkResult.isRegistered ? "success" : "danger"}>{checkResult.isRegistered ? "Registered" : "Not Found"}</Badge>
                    {checkResult.isRegistered && (
                      <div className="mt-1.5">
                        <p className="text-[10px] text-cyber-green-muted">{checkResult.jid}</p>
                        <Button size="sm" variant="ghost" className="mt-1" onClick={() => selectContact(checkPhone, checkPhone, false)}>
                          <Send size={10} className="mr-1" /> Message
                        </Button>
                      </div>
                    )}
                  </Card>
                )}
              </div>
            )}
          </>
        )}

        {/* Phone mode: groups + manual tabs */}
        {sendMode === "phone" && senderPhone && (
          <>
            <div className="flex border-b border-border">
              <button onClick={() => setLeftTab("groups")} className={tabClass("groups")}><UsersIcon size={10} className="inline mr-0.5" /> Groups</button>
              <button onClick={() => setLeftTab("manual")} className={tabClass("manual")}><UserIcon size={10} className="inline mr-0.5" /> Manual</button>
            </div>

            {leftTab === "groups" && (
              <div className="flex-1 overflow-y-auto">
                {groups.length === 0 ? <p className="text-cyber-green-muted text-xs p-2">No groups found</p> :
                  groups.map((g) => (
                    <button key={g.jid} onClick={() => selectContact(g.jid, g.name, true)}
                      className={`w-full text-left px-2 py-1.5 text-xs hover:bg-bg-hover transition-colors cursor-pointer flex items-center gap-2 ${recipient === g.jid ? "bg-cyber-green/5 border-l-2 border-cyber-green" : "border-l-2 border-transparent"}`}>
                      <UsersIcon size={12} className="text-cyber-green-muted shrink-0" />
                      <div className="min-w-0">
                        <p className="text-cyber-green truncate">{g.name}</p>
                        <p className="text-[10px] text-cyber-green-muted">{g.participants} members</p>
                      </div>
                    </button>
                  ))}
              </div>
            )}

            {leftTab === "manual" && (
              <Card className="p-3 space-y-2">
                <label className="text-[10px] text-cyber-green-dim uppercase tracking-wider block">Recipient</label>
                {/* A group JID is not a phone number, so it keeps the raw input. */}
                {isGroup ? (
                  <input value={recipient} onChange={(e) => { setRecipient(e.target.value); setRecipientName("") }}
                    placeholder="120363xxxxxxxxxxxx@g.us"
                    className="w-full bg-bg-input border border-border text-cyber-green px-2 py-1.5 text-xs font-mono focus:outline-none focus:border-cyber-green/50" />
                ) : (
                  <PhoneInput size="sm" value={recipient}
                    onChange={(value) => { setRecipient(value); setRecipientName("") }} />
                )}
                <label className="flex items-center gap-2 text-[10px] text-cyber-green cursor-pointer">
                  <input type="checkbox" checked={isGroup} onChange={(e) => { setIsGroup(e.target.checked); setRecipient(""); setRecipientName("") }} className="accent-cyber-green" />
                  Group Message
                </label>
              </Card>
            )}
          </>
        )}

        {/* WS Status (instance mode only) */}
        <div className="mt-auto">
          {sendMode === "instance" && (
            <div className="flex items-center gap-2 px-1">
              <span className={`w-1.5 h-1.5 rounded-full ${wsConnected ? "bg-cyber-green animate-pulse" : "bg-cyber-green-muted"}`} />
              <span className="text-[10px] text-cyber-green-muted">{wsConnected ? "Live" : selectedInstance ? "Connecting..." : "Idle"}</span>
              {messages.length > 0 && <Badge variant="info" className="ml-auto">{messages.length}</Badge>}
            </div>
          )}
          {sendMode === "phone" && senderPhone && (
            <p className="text-[10px] text-cyber-green-muted px-1">Sending via phone: {senderPhone}</p>
          )}
        </div>
      </div>

      {/* Right: Chat */}
      <div className="flex-1 flex flex-col min-w-0">
        {/* Media form */}
        {showMediaForm && (
          <Card className="mb-2 border-cyber-green/20">
            <div className="flex items-center justify-between mb-2">
              <h4 className="text-xs text-cyber-green-dim uppercase font-bold flex items-center gap-1"><Image size={12} /> Send Media</h4>
              <button onClick={() => setShowMediaForm(false)} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer"><X size={14} /></button>
            </div>
            <div className="space-y-2">
              <div className="flex gap-2">
                <Input label="Media URL" value={mediaUrl} onChange={(e) => setMediaUrl(e.target.value)} placeholder="https://..." className="flex-1" />
              </div>
              <Input label="Caption (optional)" value={mediaCaption} onChange={(e) => setMediaCaption(e.target.value)} />
              <div className="flex gap-2">
                <Button size="sm" onClick={handleSendMedia} loading={sendingMedia} disabled={!mediaUrl}><Link2 size={12} className="mr-1" /> Send URL</Button>
                <label className="cursor-pointer inline-flex items-center px-3 py-1.5 text-xs font-mono border bg-transparent text-cyber-green border-border hover:border-cyber-green/30 hover:bg-cyber-green/5 transition-all">
                  <Paperclip size={12} className="mr-1" /> Upload File
                  <input type="file" onChange={handleSendMediaFile} className="hidden" />
                </label>
              </div>
            </div>
          </Card>
        )}

        {/* Chat messages */}
        <Card className="flex-1 overflow-y-auto mb-2 min-h-0">
          {!senderReady ? (
            <div className="flex items-center justify-center h-full"><p className="text-cyber-green-muted text-sm">{sendMode === "phone" ? "Enter a sender phone number" : "Select an instance to start messaging"}</p></div>
          ) : !recipient ? (
            <div className="flex items-center justify-center h-full"><p className="text-cyber-green-muted text-sm">{sendMode === "phone" ? "Enter a recipient number" : "Select a contact or group from the left panel"}</p></div>
          ) : chatMessages.length === 0 ? (
            <div className="flex items-center justify-center h-full"><p className="text-cyber-green-muted text-sm">No messages yet</p></div>
          ) : (
            <div className="space-y-3 p-2">
              {chatMessages.map((msg) => (
                <div key={msg.id} className={`flex ${msg.fromMe ? "justify-end" : "justify-start"}`}>
                  <div className={`max-w-[70%] px-3 py-2 text-sm ${msg.fromMe ? "bg-cyber-green/10 border border-cyber-green/20 text-cyber-green" : "bg-bg-hover border border-border text-cyber-white"}`}>
                    {!msg.fromMe && msg.pushName && <p className="text-xs text-cyber-green-dim font-bold mb-1">{msg.pushName}</p>}
                    <p className="break-words whitespace-pre-wrap">{msg.message}</p>
                    <p className="text-[10px] text-cyber-green-muted mt-1 text-right">{new Date(msg.timestamp * 1000).toLocaleTimeString()}</p>
                  </div>
                </div>
              ))}
              <div ref={chatEndRef} />
            </div>
          )}
        </Card>

        {/* Input bar */}
        <div className="flex gap-2">
          <Button variant="ghost" size="md" onClick={() => setShowMediaForm(!showMediaForm)} disabled={!senderReady || !recipient}>
            <Paperclip size={16} />
          </Button>
          <input value={message} onChange={(e) => setMessage(e.target.value)}
            onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); handleSend() } }}
            placeholder={!senderReady ? (sendMode === "phone" ? "Enter sender phone number" : "Select an instance") : !recipient ? "Select a contact" : "Type a message..."}
            disabled={!senderReady || !recipient}
            className="flex-1 bg-bg-input border border-border text-cyber-green placeholder-cyber-green-muted/50 px-3 py-2 text-sm font-mono focus:outline-none focus:border-cyber-green/50 transition-all" />
          <Button onClick={handleSend} loading={sending} disabled={!senderReady || !recipient || !message.trim()}>
            <Send size={16} />
          </Button>
        </div>
      </div>
    </div>
  )
}
