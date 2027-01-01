import type { WsEvent } from "./types"

type WsHandler = (event: WsEvent) => void

/** A WebSocket that connects again after a lost connection, until disconnect() is called. */
export class WebSocketClient {
  private ws: WebSocket | null = null
  private handlers: Map<string, WsHandler[]> = new Map()
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null
  private url: string
  private onConnected?: (connected: boolean) => void
  private listeners: Set<() => void> = new Set()

  constructor(path: string, onConnected?: (connected: boolean) => void) {
    const proto = window.location.protocol === "https:" ? "wss:" : "ws:"
    this.url = `${proto}//${window.location.host}${path}`
    this.onConnected = onConnected
  }

  /** Reports whether the connection is open. Fits useSyncExternalStore with subscribe. */
  isConnected = () => this.ws?.readyState === WebSocket.OPEN

  /** Calls the listener after each change of isConnected. Returns the function that stops it. */
  subscribe = (listener: () => void) => {
    this.listeners.add(listener)
    return () => { this.listeners.delete(listener) }
  }

  private announce(connected: boolean) {
    this.onConnected?.(connected)
    this.listeners.forEach((listener) => listener())
  }

  connect() {
    const state = this.ws?.readyState
    if (state === WebSocket.OPEN || state === WebSocket.CONNECTING) return

    const socket = new WebSocket(this.url)
    this.ws = socket

    socket.onopen = () => {
      this.reconnectAttempts = 0
      if (this.ws === socket) this.announce(true)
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
      if (this.ws !== socket) return
      this.announce(false)
      this.scheduleReconnect()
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
