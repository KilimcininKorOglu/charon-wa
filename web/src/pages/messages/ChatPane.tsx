import { useEffect, useRef, useState } from "react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Input } from "../../components/ui/Input"
import { Send, Paperclip, Link2, X, Image } from "lucide-react"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import type { ApiResponse } from "../../lib/types"
import toast from "react-hot-toast"
import {
  mediaFileEndpoint, mediaUrlEndpoint, recipientField, textEndpoint,
  type ChatMessage, type Recipient, type Sender,
} from "./chat"

interface SendProps {
  sender: Sender
  recipient: Recipient
  /** True when both the sender and the recipient are chosen. */
  ready: boolean
  /** Adds a sent message to the open chat. */
  onSent: (text: string) => void
}

function MediaForm({ open, onClose, sender, recipient, ready, onSent }: SendProps & { open: boolean; onClose: () => void }) {
  const [mediaUrl, setMediaUrl] = useState("")
  const [mediaCaption, setMediaCaption] = useState("")
  const [sendingMedia, setSendingMedia] = useState(false)
  const { address, isGroup } = recipient

  const handleSendMedia = async () => {
    if (!mediaUrl || !ready) return
    setSendingMedia(true)
    try {
      const body = { [recipientField(isGroup)]: address, mediaUrl, caption: mediaCaption || undefined }
      const res = await api.post<ApiResponse>(mediaUrlEndpoint(sender, isGroup), body)
      if (res.data.success) {
        toast.success("Media sent")
        onSent(`[Media] ${mediaCaption || mediaUrl}`)
        onClose()
        setMediaUrl("")
        setMediaCaption("")
      } else { toast.error(res.data.message) }
    } catch (err) { toast.error(apiFailure(err, "Failed to send media").message) } finally { setSendingMedia(false) }
  }

  const handleSendMediaFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file || !ready) return
    setSendingMedia(true)
    const formData = new FormData()
    formData.append("file", file)
    formData.append(recipientField(isGroup), address)
    if (mediaCaption) formData.append("caption", mediaCaption)
    try {
      const res = await api.post<ApiResponse>(mediaFileEndpoint(sender, isGroup), formData, { headers: { "Content-Type": "multipart/form-data" } })
      if (res.data.success) {
        toast.success("Media sent")
        onSent(`[File] ${[file.name, mediaCaption].filter(Boolean).join("\n")}`)
        setMediaCaption("")
      } else { toast.error(res.data.message) }
    } catch (err) { toast.error(apiFailure(err, "Failed to send media").message) } finally { setSendingMedia(false); e.target.value = "" }
  }

  // A closed form keeps its text, so the component stays mounted.
  if (!open) return null
  return (
    <Card className="mb-2 border-cyber-green/20">
      <div className="flex items-center justify-between mb-2">
        <h4 className="text-xs text-cyber-green-dim uppercase font-bold flex items-center gap-1"><Image size={12} /> Send Media</h4>
        <button onClick={onClose} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer" title="Close"><X size={14} /></button>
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
  )
}

function MessageBubble({ msg }: { msg: ChatMessage }) {
  return (
    <div className={`flex ${msg.fromMe ? "justify-end" : "justify-start"}`}>
      <div className={`max-w-[70%] px-3 py-2 text-sm ${msg.fromMe ? "bg-cyber-green/10 border border-cyber-green/20 text-cyber-green" : "bg-bg-hover border border-border text-cyber-white"}`}>
        {!msg.fromMe && msg.pushName && <p className="text-xs text-cyber-green-dim font-bold mb-1">{msg.pushName}</p>}
        <p className="break-words whitespace-pre-wrap">{msg.message}</p>
        <p className="text-[10px] text-cyber-green-muted mt-1 text-right">{new Date(msg.timestamp * 1000).toLocaleTimeString()}</p>
      </div>
    </div>
  )
}

/** Says what is missing before the chat can start, or nothing. */
function missingStep(sender: Sender, senderReady: boolean, hasRecipient: boolean): string {
  const byPhone = sender.mode === "phone"
  if (!senderReady) return byPhone ? "Enter a sender phone number" : "Select an instance to start messaging"
  if (!hasRecipient) return byPhone ? "Enter a recipient number" : "Select a contact or group from the left panel"
  return ""
}

function inputPlaceholder(sender: Sender, senderReady: boolean, hasRecipient: boolean): string {
  if (!senderReady) return sender.mode === "phone" ? "Enter sender phone number" : "Select an instance"
  return hasRecipient ? "Type a message..." : "Select a contact"
}

function ChatLog({ messages, openChat, hint }: { messages: ChatMessage[]; openChat: string; hint: string }) {
  const chatEndRef = useRef<HTMLDivElement>(null)
  const chatMessages = messages.filter((m) => m.chat === openChat)
  const notice = hint || (chatMessages.length === 0 ? "No messages yet" : "")

  useEffect(() => { chatEndRef.current?.scrollIntoView({ behavior: "smooth" }) }, [messages, openChat])

  return (
    <Card className="flex-1 overflow-y-auto mb-2 min-h-0">
      {notice ? (
        <div className="flex items-center justify-center h-full"><p className="text-cyber-green-muted text-sm">{notice}</p></div>
      ) : (
        <div className="space-y-3 p-2">
          {chatMessages.map((msg) => <MessageBubble key={msg.id} msg={msg} />)}
          <div ref={chatEndRef} />
        </div>
      )}
    </Card>
  )
}

interface ChatPaneProps {
  sender: Sender
  senderReady: boolean
  recipient: Recipient
  messages: ChatMessage[]
  openChat: string
  onSent: (text: string) => void
}

/** The right side: the open chat, the media form and the input bar. */
export function ChatPane({ sender, senderReady, recipient, messages, openChat, onSent }: ChatPaneProps) {
  const [message, setMessage] = useState("")
  const [sending, setSending] = useState(false)
  const [showMediaForm, setShowMediaForm] = useState(false)
  const { address, isGroup } = recipient
  const ready = senderReady && !!address

  const handleSend = async () => {
    // Enter reaches this also while the button is disabled.
    if (sending || !message.trim() || !senderReady || !address.trim()) return
    setSending(true)
    try {
      const res = await api.post<ApiResponse>(textEndpoint(sender, isGroup), { [recipientField(isGroup)]: address, message })
      if (res.data.success) {
        onSent(message)
        setMessage((current) => (current === message ? "" : current)) // a text typed meanwhile stays
      } else { toast.error(res.data.message) }
    } catch (err) { toast.error(apiFailure(err, "Failed to send message").message) } finally { setSending(false) }
  }

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); handleSend() }
  }

  return (
    <div className="flex-1 flex flex-col min-w-0">
      <MediaForm open={showMediaForm} onClose={() => setShowMediaForm(false)} sender={sender} recipient={recipient} ready={ready} onSent={onSent} />

      <ChatLog messages={messages} openChat={openChat} hint={missingStep(sender, senderReady, !!address)} />

      {/* Input bar */}
      <div className="flex gap-2">
        <Button variant="ghost" size="md" onClick={() => setShowMediaForm(!showMediaForm)} disabled={!ready} title="Attach a file">
          <Paperclip size={16} />
        </Button>
        <input value={message} onChange={(e) => setMessage(e.target.value)}
          onKeyDown={handleKeyDown}
          placeholder={inputPlaceholder(sender, senderReady, !!address)}
          disabled={!ready}
          className="flex-1 bg-bg-input border border-border text-cyber-green placeholder-cyber-green-muted/50 px-3 py-2 text-sm font-mono focus:outline-none focus:border-cyber-green/50 transition-all" />
        <Button onClick={handleSend} loading={sending} disabled={!ready || !message.trim()} title="Send the message">
          <Send size={16} />
        </Button>
      </div>
    </div>
  )
}
