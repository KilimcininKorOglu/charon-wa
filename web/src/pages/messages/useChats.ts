import { useEffect, useRef, useState } from "react"
import type { WsEvent } from "../../lib/types"
import { chatKey, type ChatMessage, type SendMode } from "./chat"

let localMessages = 0

/** ID of a message without one from WhatsApp. crypto.randomUUID does not exist over plain HTTP. */
const localMessageID = () => `local-${++localMessages}`

/** Compares two writers. The same person can write from another device (":2" before the "@"). */
const samePerson = (a: string, b: string) => a.replace(/:\d+(?=@)/, "") === b.replace(/:\d+(?=@)/, "")

/** Holds the messages of this visit and receives new ones while an instance is selected. */
export function useChats(selectedInstance: string, sendMode: SendMode, openChat: string) {
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [unread, setUnread] = useState<Record<string, number>>({})
  const [wsConnected, setWsConnected] = useState(false)
  const openChatRef = useRef(openChat)

  // WebSocket for incoming messages (instance mode only)
  useEffect(() => {
    if (!selectedInstance || sendMode !== "instance") return

    const proto = window.location.protocol === "https:" ? "wss:" : "ws:"
    const socket = new WebSocket(`${proto}//${window.location.host}/api/listen/${selectedInstance}`)
    socket.onopen = () => setWsConnected(true)
    socket.onclose = () => setWsConnected(false)
    socket.onerror = () => setWsConnected(false)
    socket.onmessage = (event) => {
      try {
        const wsEvent: WsEvent = JSON.parse(event.data)
        if (wsEvent.event === "incoming_message") {
          const data = wsEvent.data as Record<string, unknown>
          const chat = chatKey(data.chat as string)
          if (data.edited_message_id) {
            const edited = (m: ChatMessage) => m.id === data.edited_message_id && m.chat === chat && samePerson(m.from, data.from as string)
            if (data.message) setMessages((prev) => prev.map((m) => (edited(m) ? { ...m, message: data.message as string } : m)))
            return
          }
          if (chat !== openChatRef.current) setUnread((prev) => ({ ...prev, [chat]: (prev[chat] ?? 0) + 1 }))
          setMessages((prev) => [...prev, {
            id: (data.message_id as string) || localMessageID(),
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

    return () => { socket.close(); setWsConnected(false) }
  }, [selectedInstance, sendMode])

  // The socket handler outlives a change of the chat, so it reads the ref.
  useEffect(() => { openChatRef.current = openChat }, [openChat])

  const clearChats = () => { setMessages([]); setUnread({}) }

  const markRead = (chat: string) => setUnread((prev) => ({ ...prev, [chat]: 0 }))

  const addOwnMessage = (chat: string, message: string) => {
    setMessages((prev) => [...prev, {
      id: localMessageID(), chat, from: "me", message, fromMe: true, timestamp: Math.floor(Date.now() / 1000),
    }])
  }

  return { messages, unread, wsConnected, clearChats, markRead, addOwnMessage }
}
