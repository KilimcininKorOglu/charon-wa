import { useCallback, useEffect, useState, type FormEvent } from "react"
import { Copy, LogIn } from "lucide-react"
import toast from "react-hot-toast"
import { Button } from "../../components/ui/Button"
import { Card } from "../../components/ui/Card"
import { CheckField } from "../../components/ui/CheckField"
import { Input } from "../../components/ui/Input"
import { LoadError } from "../../components/ui/LoadError"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import type { ApiResponse } from "../../lib/types"

interface SSOConfig {
  enabled: boolean
  issuer_url: string
  client_id: string
  /** The server never sends the secret itself. */
  client_secret_set: boolean
  trust_email: boolean
  auto_create: boolean
  allowed_domains: string[]
  default_role: string
  password_login_disabled: boolean
  redirect_url: string
}

interface SSOForm extends SSOConfig {
  client_secret: string
  /** The domains as typed, with commas between them. */
  domains: string
}

const formOf = (config: SSOConfig): SSOForm => ({ ...config, client_secret: "", domains: config.allowed_domains.join(", ") })

interface FieldsProps {
  form: SSOForm
  onChange: (change: Partial<SSOForm>) => void
}

function RedirectAddress({ url }: { url: string }) {
  const copy = async () => {
    try {
      // Over plain HTTP the browser has no navigator.clipboard, which also throws here.
      await navigator.clipboard.writeText(url)
      toast.success("Copied to clipboard")
    } catch { toast.error("The browser did not allow copying. Select the address and copy it by hand.") }
  }
  return (
    <div>
      <p className="text-xs text-cyber-green-dim uppercase tracking-wider mb-1.5">Redirect Address for the Provider</p>
      <div className="flex items-center gap-2">
        <code className="text-sm text-cyber-green select-all break-all">{url}</code>
        <button type="button" onClick={copy} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer shrink-0" title="Copy the redirect address">
          <Copy size={14} />
        </button>
      </div>
    </div>
  )
}

function ProviderFields({ form, onChange }: FieldsProps) {
  return (
    <div className="space-y-3">
      <Input label="Issuer Address" type="url" value={form.issuer_url} required={form.enabled} placeholder="https://accounts.google.com"
        onChange={(e) => onChange({ issuer_url: e.target.value })} />
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <Input label="Client ID" value={form.client_id} required={form.enabled} autoComplete="off"
          onChange={(e) => onChange({ client_id: e.target.value })} />
        <Input label="Client Secret" type="password" value={form.client_secret} autoComplete="new-password"
          placeholder={form.client_secret_set ? "Leave empty to keep the current one" : ""}
          onChange={(e) => onChange({ client_secret: e.target.value })} />
      </div>
      <RedirectAddress url={form.redirect_url} />
    </div>
  )
}

function AccountFields({ form, onChange }: FieldsProps) {
  return (
    <div className="space-y-3">
      <CheckField checked={form.trust_email} onChange={(trust_email) => onChange({ trust_email })}>
        Trust unverified email addresses (Microsoft Entra ID needs this)
      </CheckField>
      {form.trust_email && (
        <p className="text-xs text-cyber-warning">
          Use this only with a provider that your organization manages. Anyone who can set another person's email
          address there can open that person's account here.
        </p>
      )}
      <CheckField checked={form.auto_create} onChange={(auto_create) => onChange({ auto_create })}>
        Create an account at the first sign-in
      </CheckField>
      {form.auto_create && (
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Input label="Allowed Email Domains" value={form.domains} required placeholder="example.com, example.org"
            onChange={(e) => onChange({ domains: e.target.value })} />
          <div className="flex flex-col gap-1.5">
            <label htmlFor="sso-role" className="text-xs text-cyber-green-dim uppercase tracking-wider">Role of New Accounts</label>
            <select id="sso-role" value={form.default_role} onChange={(e) => onChange({ default_role: e.target.value })}
              className="bg-bg-input border border-border text-cyber-green px-3 py-2 text-sm font-mono focus:outline-none focus:border-cyber-green/50 cursor-pointer">
              <option value="user">user</option>
              <option value="viewer">viewer</option>
            </select>
          </div>
        </div>
      )}
      <CheckField checked={form.password_login_disabled} onChange={(password_login_disabled) => onChange({ password_login_disabled })}>
        Turn off password sign-in for everyone except admins
      </CheckField>
    </div>
  )
}

/** The SSO settings of the System page. Only an admin may load them. */
export function SSOSettings() {
  const [form, setForm] = useState<SSOForm | null>(null)
  const [error, setError] = useState("")
  const [saving, setSaving] = useState(false)

  const load = useCallback(async () => {
    try {
      const res = await api.get<ApiResponse<SSOConfig>>("/api/system/sso")
      if (res.data.data) setForm(formOf(res.data.data))
      setError("")
    } catch (err) { setError(apiFailure(err, "Failed to load the SSO settings").message) }
  }, [])

  useEffect(() => { load() }, [load])

  const save = async (e: FormEvent) => {
    e.preventDefault()
    if (!form) return
    setSaving(true)
    try {
      const { domains, ...settings } = form
      const res = await api.post<ApiResponse<SSOConfig>>("/api/system/sso", { ...settings, allowed_domains: domains.split(",") })
      if (res.data.data) setForm(formOf(res.data.data))
      toast.success(res.data.message)
    } catch (err) {
      toast.error(apiFailure(err, "Failed to save the SSO settings").message)
    } finally { setSaving(false) }
  }

  const change = (values: Partial<SSOForm>) => setForm((prev) => prev && { ...prev, ...values })

  if (error) return <Card className="mt-6"><LoadError message={error} onRetry={load} /></Card>
  if (!form) return <Card className="mt-6 animate-pulse"><div className="h-60 bg-bg-hover rounded" /></Card>

  return (
    <form onSubmit={save} className="mt-6">
      <Card className="mb-6 space-y-5">
        <div className="flex items-center gap-2">
          <LogIn size={16} className="text-cyber-green-dim" />
          <h3 className="text-sm font-bold text-cyber-green-dim uppercase tracking-wider">Single Sign-On (SSO)</h3>
        </div>
        <CheckField checked={form.enabled} onChange={(enabled) => change({ enabled })}>Allow sign-in with SSO</CheckField>
        <ProviderFields form={form} onChange={change} />
        <AccountFields form={form} onChange={change} />
      </Card>
      <Button type="submit" loading={saving} size="lg">Save SSO Settings</Button>
    </form>
  )
}
