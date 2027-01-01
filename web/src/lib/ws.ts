import type { WsEvent } from "./types"

type WsHandler = (event: WsEvent) => void

class WebSocketClient {
  private ws: WebSocket | null = null
  private handlers: Map<string, WsHandler[]> = new Map()
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null
  private url: string

  constructor(path: string) {
    const proto = window.location.protocol === "https:" ? "wss:" : "ws:"
    this.url = `${proto}//${window.location.host}${path}`
  }

  connect() {
    const state = this.ws?.readyState
    if (state === WebSocket.OPEN || state === WebSocket.CONNECTING) return

    const socket = new WebSocket(this.url)
    this.ws = socket

    socket.onopen = () => {
      this.reconnectAttempts = 0
    }

    socket.onmessage = (event) => {
      try {
        const wsEvent: WsEvent = JSON.parse(event.data)
        const handlers = this.handlers.get(wsEvent.event) || []
        handlers.forEach((h) => h(wsEvent))

        // Also fire wildcard handlers
        const wildcardHandlers = this.handlers.get("*") || []
        wildcardHandlers.forEach((h) => h(wsEvent))
      } catch {
        // Ignore non-JSON messages
      }
    }

    socket.onclose = () => {
      // disconnect() drops the socket first, so only a lost connection matches.
      if (this.ws === socket) this.scheduleReconnect()
    }

    socket.onerror = () => {
      socket.close()
    }
  }

  disconnect() {
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
    const socket = this.ws
    this.ws = null
    this.reconnectAttempts = 0
    socket?.close()
  }

  on(event: string, handler: WsHandler) {
    const existing = this.handlers.get(event) || []
    existing.push(handler)
    this.handlers.set(event, existing)
  }

  off(event: string, handler: WsHandler) {
    const existing = this.handlers.get(event) || []
    this.handlers.set(
      event,
      existing.filter((h) => h !== handler)
    )
  }

  private reconnectAttempts = 0

  private scheduleReconnect() {
    if (this.reconnectTimer) return
    // Exponential backoff: 3s, 6s, 12s, 24s, max 30s
    const delay = Math.min(3000 * Math.pow(2, this.reconnectAttempts), 30000)
    this.reconnectAttempts++
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null
      this.connect()
    }, delay)
  }
}

export const globalWs = new WebSocketClient("/ws")
