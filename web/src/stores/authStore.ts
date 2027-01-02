import { create } from "zustand"
import type { User, AuthResponse, ApiResponse } from "../lib/types"
import api from "../lib/api"
import { apiFailure } from "../lib/apiError"
import { globalWs } from "../lib/ws"

interface AuthState {
  user: User | null
  isAuthenticated: boolean
  /** False until the first profile request shows whether the session cookie is valid. */
  sessionChecked: boolean
  /** Why the server could not tell whether the session is valid, else empty. */
  sessionError: string

  login: (username: string, password: string) => Promise<void>
  /**
   * Shows the login page, or for a user of SSO the sign-out page of the provider. Rejects,
   * and keeps the user signed in, when the server did not end the session.
   */
  logout: () => Promise<void>
  /** Shows the login page after the server already ended the session. */
  endSession: () => void
  fetchProfile: () => Promise<void>
  setUser: (user: User) => void
}

export const useAuthStore = create<AuthState>((set, get) => ({
  user: null,
  isAuthenticated: false,
  sessionChecked: false,
  sessionError: "",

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
    const res = await api.post<ApiResponse<{ sso_logout_url?: string }>>("/logout")
    get().endSession()
    const target = res.data.data?.sso_logout_url
    if (target) window.location.assign(target)
  },

  endSession: () => {
    globalWs.disconnect()
    set({ user: null, isAuthenticated: false })
  },

  fetchProfile: async () => {
    try {
      const res = await api.get<ApiResponse<User>>("/api/me")
      const user = res.data.data ?? null
      set({ user, isAuthenticated: user !== null, sessionChecked: true, sessionError: "" })
    } catch (err) {
      const failure = apiFailure(err, "The server did not answer")
      // Any other failure says nothing about the session, so it must not end it.
      if (failure.status === 401) set({ user: null, isAuthenticated: false, sessionChecked: true, sessionError: "" })
      else set({ sessionError: failure.message })
    }
  },

  setUser: (user) => set({ user }),
}))
