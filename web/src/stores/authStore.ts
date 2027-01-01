import { create } from "zustand"
import type { User, AuthResponse, ApiResponse } from "../lib/types"
import api from "../lib/api"
import { globalWs } from "../lib/ws"

interface AuthState {
  user: User | null
  isAuthenticated: boolean
  /** False until the first profile request shows whether the session cookie is valid. */
  sessionChecked: boolean

  login: (username: string, password: string) => Promise<void>
  /** Rejects, and keeps the user signed in, when the server did not end the session. */
  logout: () => Promise<void>
  fetchProfile: () => Promise<void>
  setUser: (user: User) => void
}

export const useAuthStore = create<AuthState>((set) => ({
  user: null,
  isAuthenticated: false,
  sessionChecked: false,

  login: async (username, password) => {
    const res = await api.post<ApiResponse<AuthResponse>>("/login", { username, password })
    if (res.data.success && res.data.data) {
      const { user } = res.data.data
      set({ user, isAuthenticated: true })
    } else {
      throw new Error(res.data.message)
    }
  },

  logout: async () => {
    await api.post("/logout")
    globalWs.disconnect()
    set({ user: null, isAuthenticated: false })
  },

  fetchProfile: async () => {
    try {
      const res = await api.get<ApiResponse<User>>("/api/me")
      if (res.data.success && res.data.data) {
        set({ user: res.data.data, isAuthenticated: true })
      }
    } catch {
      set({ user: null, isAuthenticated: false })
    } finally {
      set({ sessionChecked: true })
    }
  },

  setUser: (user) => set({ user }),
}))
