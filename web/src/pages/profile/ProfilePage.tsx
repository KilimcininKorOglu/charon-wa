import { useState, useEffect, useCallback, type FormEvent } from "react"
import { useAuthStore } from "../../stores/authStore"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Input } from "../../components/ui/Input"
import { Badge } from "../../components/ui/Badge"
import { CountrySelect } from "../../components/ui/CountrySelect"
import { FileButton } from "../../components/ui/FileButton"
import { IconButton } from "../../components/ui/IconButton"
import { PageHeader, SectionTitle } from "../../components/ui/PageHeader"
import { UserCircle, Key, Upload, Plus, Copy, X } from "lucide-react"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import { confirmAction } from "../../lib/confirm"
import { useSystemRegion } from "../../lib/phone"
import type { ApiResponse, User, APIKey } from "../../lib/types"
import { ApiKeyList } from "./ApiKeyList"
import { MCPAddresses } from "./MCPAddresses"
import toast from "react-hot-toast"

export function ProfilePage() {
  const { user, setUser, endSession } = useAuthStore()
  const [fullName, setFullName] = useState("")
  const [phoneRegion, setPhoneRegion] = useState("")
  const [saving, setSaving] = useState(false)
  const systemRegion = useSystemRegion()

  const [oldPassword, setOldPassword] = useState("")
  const [newPassword, setNewPassword] = useState("")
  const [changingPassword, setChangingPassword] = useState(false)

  const [uploading, setUploading] = useState(false)

  // API Keys
  const [apiKeys, setApiKeys] = useState<APIKey[]>([])
  const [keysError, setKeysError] = useState("")
  const [showCreateKey, setShowCreateKey] = useState(false)
  const [newKeyName, setNewKeyName] = useState("")
  const [newKeyApp, setNewKeyApp] = useState("")
  const [creatingKey, setCreatingKey] = useState(false)
  const [generatedKey, setGeneratedKey] = useState("")

  useEffect(() => {
    if (user) {
      setFullName(user.full_name || "")
      setPhoneRegion(user.phone_default_region || "")
    }
  }, [user])

  const fetchApiKeys = useCallback(async () => {
    try {
      const res = await api.get<ApiResponse<APIKey[]>>("/api/api-keys")
      if (res.data.success && res.data.data) setApiKeys(res.data.data)
      setKeysError("")
    } catch (err) { setKeysError(apiFailure(err, "Failed to load the API keys").message) }
  }, [])

  useEffect(() => { fetchApiKeys() }, [fetchApiKeys])

  const handleCreateKey = async () => {
    if (!newKeyName) return
    setCreatingKey(true)
    try {
      const res = await api.post<ApiResponse<{ id: number; key: string }>>("/api/api-keys", {
        name: newKeyName, application: newKeyApp || undefined,
      })
      if (res.data.success && res.data.data) {
        setGeneratedKey(res.data.data.key)
        setNewKeyName("")
        setNewKeyApp("")
        fetchApiKeys()
      } else { toast.error(res.data.message) }
    } catch (err) { toast.error(apiFailure(err, "Failed to create API key").message) } finally { setCreatingKey(false) }
  }

  const handleDeleteKey = async ({ id, name }: APIKey) => {
    if (!await confirmAction({ title: `Delete the API key ${name}?`, text: "Every application that uses it stops working.", action: "Delete the key" })) return
    try {
      await api.delete(`/api/api-keys/${id}`)
      toast.success("API key deleted")
      fetchApiKeys()
    } catch (err) { toast.error(apiFailure(err, "Failed to delete").message) }
  }

  const copyToClipboard = async (text: string) => {
    try {
      // Over plain HTTP the browser has no navigator.clipboard, which also throws here.
      await navigator.clipboard.writeText(text)
      toast.success("Copied to clipboard")
    } catch { toast.error("The browser did not allow copying. Select the key and copy it by hand.") }
  }

  const handleUpdateProfile = async (e: FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      const res = await api.put<ApiResponse<User>>("/api/me", {
        full_name: fullName,
        phone_default_region: phoneRegion,
      })
      if (res.data.success && res.data.data) {
        setUser(res.data.data)
        toast.success("Profile updated")
      }
    } catch (err) {
      toast.error(apiFailure(err, "Failed to update profile").message)
    } finally {
      setSaving(false)
    }
  }

  const handleChangePassword = async (e: FormEvent) => {
    e.preventDefault()
    if (newPassword.length < 6) {
      toast.error("Password must be at least 6 characters")
      return
    }
    setChangingPassword(true)
    try {
      const res = await api.put<ApiResponse>("/api/me/password", {
        old_password: oldPassword,
        new_password: newPassword,
      })
      // The change also ended this session, so every further request would fail.
      toast.success(res.data.message)
      endSession()
    } catch (err) {
      toast.error(apiFailure(err, "Failed to change password").message)
    } finally {
      setChangingPassword(false)
    }
  }

  const handleAvatarUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return

    const formData = new FormData()
    formData.append("avatar", file)

    setUploading(true)
    try {
      const res = await api.post<ApiResponse<{ avatar_url: string }>>("/api/me/avatar", formData, {
        headers: { "Content-Type": "multipart/form-data" },
      })
      if (res.data.success && res.data.data && user) {
        setUser({ ...user, avatar_url: res.data.data.avatar_url })
        toast.success("Avatar uploaded")
      } else {
        toast.error(res.data.message)
      }
    } catch (err) {
      toast.error(apiFailure(err, "Failed to upload avatar").message)
    } finally {
      setUploading(false)
      e.target.value = ""
    }
  }

  if (!user) return null

  return (
    <div className="max-w-2xl">
      <PageHeader title="Profile" />

      {/* User Info */}
      <Card className="mb-6">
        <div className="flex flex-wrap items-center gap-4">
          {user.avatar_url ? (
            <img
              src={user.avatar_url}
              alt="Avatar"
              className="w-16 h-16 rounded border border-border object-cover"
            />
          ) : (
            <div className="w-16 h-16 rounded border border-border bg-bg-hover flex items-center justify-center">
              <UserCircle size={32} className="text-cyber-green-muted" />
            </div>
          )}
          <div className="flex-1 basis-40 min-w-0">
            <p className="text-lg font-bold text-cyber-green break-words">{user.username}</p>
            <p className="text-sm text-cyber-green-muted break-words">{user.email}</p>
            <div className="flex gap-2 mt-1">
              <Badge variant={user.is_active ? "success" : "danger"}>
                {user.is_active ? "Active" : "Inactive"}
              </Badge>
              <Badge variant="info">{user.role}</Badge>
            </div>
          </div>
          <FileButton accept="image/jpeg,image/png,image/webp" loading={uploading} onChange={handleAvatarUpload}>
            <Upload size={12} className="mr-1.5" /> Upload Avatar
          </FileButton>
        </div>
      </Card>

      {/* Edit Profile */}
      <Card className="mb-6">
        <SectionTitle icon={<UserCircle size={16} />}>Edit Profile</SectionTitle>
        <form onSubmit={handleUpdateProfile} className="mt-4 space-y-4">
          <Input label="Username" value={user.username} disabled />
          <Input label="Email" value={user.email} disabled />
          <Input
            label="Full Name"
            value={fullName}
            onChange={(e) => setFullName(e.target.value)}
            placeholder="Enter full name"
          />
          <CountrySelect
            label="Default Phone Country"
            value={phoneRegion}
            onChange={setPhoneRegion}
            emptyLabel={`Follow the system default (${systemRegion})`}
          />
          <p className="text-xs text-cyber-green-muted">
            Preselects the country in every phone field. It does not change which numbers the
            server accepts, because a phone field always sends the full international number.
          </p>
          <Button type="submit" loading={saving}>
            Save Changes
          </Button>
        </form>
      </Card>

      {/* Change Password. An account that SSO created has none. */}
      {user.auth_provider === "local" && <Card className="mb-6">
        <SectionTitle icon={<Key size={16} />}>Change Password</SectionTitle>
        <form onSubmit={handleChangePassword} className="mt-4 space-y-4">
          <Input
            label="Current Password"
            type="password"
            autoComplete="current-password"
            value={oldPassword}
            onChange={(e) => setOldPassword(e.target.value)}
            required
          />
          <Input
            label="New Password"
            type="password"
            autoComplete="new-password"
            value={newPassword}
            onChange={(e) => setNewPassword(e.target.value)}
            placeholder="Minimum 6 characters"
            required
            minLength={6}
          />
          <Button type="submit" loading={changingPassword} variant="outline">
            Update Password
          </Button>
        </form>
      </Card>}

      {/* API Keys */}
      <Card>
        <div className="flex flex-wrap items-center justify-between gap-2 mb-4">
          <SectionTitle icon={<Key size={16} />}>API Keys</SectionTitle>
          <Button size="sm" onClick={() => { setShowCreateKey(true); setGeneratedKey("") }}>
            <Plus size={14} className="mr-1" /> Generate Key
          </Button>
        </div>

        {/* Generated key banner (shown once) */}
        {generatedKey && (
          <div className="mb-4 p-3 border border-cyber-green/30 bg-cyber-green/5">
            <p className="text-xs text-cyber-green-dim uppercase mb-1.5">Your new API key (shown once):</p>
            <div className="flex items-center gap-2">
              <code className="flex-1 text-xs text-cyber-green font-mono bg-bg-input px-2 py-1.5 border border-border select-all break-all">{generatedKey}</code>
              <IconButton onClick={() => copyToClipboard(generatedKey)} title="Copy the key"><Copy size={14} /></IconButton>
            </div>
            <Button size="sm" variant="outline" className="mt-3" onClick={() => setGeneratedKey("")}>Hide the key</Button>
          </div>
        )}

        {/* Create key form */}
        {showCreateKey && !generatedKey && (
          <div className="mb-4 p-3 border border-border space-y-3">
            <div className="flex items-center justify-between">
              <h3 className="text-xs text-cyber-green-dim uppercase font-bold">New API Key</h3>
              <IconButton onClick={() => setShowCreateKey(false)} title="Close"><X size={14} /></IconButton>
            </div>
            <Input label="Name" value={newKeyName} onChange={(e) => setNewKeyName(e.target.value)} placeholder="e.g. Marketing CRM" />
            <Input label="Application (optional)" value={newKeyApp} onChange={(e) => setNewKeyApp(e.target.value)} placeholder="Lock to specific application" />
            <Button size="sm" onClick={handleCreateKey} loading={creatingKey} disabled={!newKeyName}>Generate</Button>
          </div>
        )}

        <ApiKeyList keys={apiKeys} error={keysError} onRetry={fetchApiKeys} onDelete={handleDeleteKey} />
        <MCPAddresses isAdmin={user.role === "admin"} />
      </Card>
    </div>
  )
}
