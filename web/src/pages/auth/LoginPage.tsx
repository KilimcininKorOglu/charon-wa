import { useEffect, useState, type FormEvent } from "react"
import { useNavigate, useSearchParams } from "react-router-dom"
import { useAuthStore } from "../../stores/authStore"
import { Button } from "../../components/ui/Button"
import { Input } from "../../components/ui/Input"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import type { ApiResponse } from "../../lib/types"
import toast from "react-hot-toast"

interface LoginWays {
  enabled: boolean
  /** False when only admins may use a password. */
  password_login: boolean
}

/** Texts for the codes that the server puts into the address after a refused SSO login. */
const ssoErrors: Record<string, string> = {
  disabled: "SSO sign-in is off.",
  unavailable: "The SSO provider does not answer. Try again later.",
  expired: "The sign-in took too long or started in another browser. Try again.",
  denied: "The SSO provider refused the sign-in.",
  email_not_verified: "The SSO provider did not confirm your email address. Ask an admin.",
  no_account: "There is no account for your email address. Ask an admin.",
  email_taken: "The account with your email address belongs to another SSO user. Ask an admin.",
  account_disabled: "Your account is disabled. Ask an admin.",
}

/** Returns null until the server answers. Without an answer the password form is shown. */
function useLoginWays(): LoginWays | null {
  const [ways, setWays] = useState<LoginWays | null>(null)
  useEffect(() => {
    const load = async () => {
      const passwordOnly = { enabled: false, password_login: true }
      try {
        const res = await api.get<ApiResponse<LoginWays>>("/auth/sso")
        setWays(res.data.data ?? passwordOnly)
      } catch (err) {
        toast.error(apiFailure(err, "Failed to check for SSO").message)
        setWays(passwordOnly)
      }
    }
    load()
  }, [])
  return ways
}

function PasswordForm({ variant }: { variant: "primary" | "outline" }) {
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [loading, setLoading] = useState(false)
  const login = useAuthStore((s) => s.login)
  const navigate = useNavigate()

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setLoading(true)
    try {
      await login(username, password)
      toast.success("Access granted")
      navigate("/")
    } catch (err) {
      toast.error(apiFailure(err, "Login failed").message)
    } finally {
      setLoading(false)
    }
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-4">
      <Input
        label="Username"
        value={username}
        onChange={(e) => setUsername(e.target.value)}
        placeholder="Enter username"
        autoFocus
        required
      />
      <Input
        label="Password"
        type="password"
        value={password}
        onChange={(e) => setPassword(e.target.value)}
        placeholder="Enter password"
        required
      />
      <Button type="submit" loading={loading} variant={variant} className="w-full">
        Initialize Session
      </Button>
    </form>
  )
}

function SSOLogin({ passwordLogin }: { passwordLogin: boolean }) {
  const [showPassword, setShowPassword] = useState(passwordLogin)
  return (
    <div className="space-y-6">
      <Button className="w-full" onClick={() => window.location.assign("/auth/sso/login")}>Sign in with SSO</Button>
      {showPassword ? (
        <PasswordForm variant="outline" />
      ) : (
        <Button variant="ghost" size="sm" className="w-full" onClick={() => setShowPassword(true)}>Sign in as admin with a password</Button>
      )}
    </div>
  )
}

export function LoginPage() {
  const ways = useLoginWays()
  const [params] = useSearchParams()
  const code = params.get("sso_error")

  return (
    <div className="min-h-screen flex items-center justify-center bg-bg-primary">
      <div className="w-full max-w-sm">
        {/* Header */}
        <div className="text-center mb-8">
          <img src="/favicon.svg" alt="" className="w-20 h-20 mx-auto mb-4" />
          <h1 className="text-3xl font-bold text-cyber-green tracking-wider">
            Charon
          </h1>
          <p className="text-xs text-cyber-green-muted mt-2 uppercase tracking-[0.3em]">
            Authentication Required
          </p>
        </div>

        {code && (
          <p role="alert" className="text-sm text-cyber-danger text-center mb-4">
            {ssoErrors[code] ?? "The sign-in with SSO failed. Try again or ask an admin."}
          </p>
        )}

        {ways && (
          <div className="bg-bg-card border border-border p-6">
            {ways.enabled ? <SSOLogin passwordLogin={ways.password_login} /> : <PasswordForm variant="primary" />}
          </div>
        )}
      </div>
    </div>
  )
}
