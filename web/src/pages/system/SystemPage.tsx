import { useEffect, useState, type FormEvent } from "react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Input } from "../../components/ui/Input"
import { CountrySelect } from "../../components/ui/CountrySelect"
import { Settings, Upload, Building2, Phone } from "lucide-react"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import { reloadSystemRegion } from "../../lib/phone"
import { useAuthStore } from "../../stores/authStore"
import type { ApiResponse } from "../../lib/types"
import { MCPSettings } from "./MCPSettings"
import { SSOSettings } from "./SSOSettings"
import toast from "react-hot-toast"

interface SystemIdentity {
  company_name?: string
  company_short_name?: string
  company_address?: string
  company_phone?: string
  company_email?: string
  company_website?: string
  company_description?: string
  ico_url?: string
  logo_url?: string
  second_logo_url?: string
}

interface PhoneConfig {
  defaultRegion?: string
}

const textFields = [
  "company_name",
  "company_short_name",
  "company_address",
  "company_phone",
  "company_email",
  "company_website",
  "company_description",
] as const

const brandImages = [
  { inputId: "ico-upload", formKey: "ico", urlKey: "ico_url", label: "Favicon", size: "w-10 h-10" },
  { inputId: "logo-upload", formKey: "logo", urlKey: "logo_url", label: "Logo", size: "h-10" },
  { inputId: "second-logo-upload", formKey: "second_logo", urlKey: "second_logo_url", label: "Secondary Logo", size: "h-10" },
] as const

const fileInput = (id: string) => document.getElementById(id) as HTMLInputElement | null

function identityForm(identity: SystemIdentity): FormData {
  const formData = new FormData()
  for (const field of textFields) {
    const value = identity[field]
    // An empty value clears the stored one. A field is undefined when the server sent
    // none or the page could not load, so it must not go along.
    if (value !== undefined) formData.append(field, value)
  }
  for (const { inputId, formKey } of brandImages) {
    const file = fileInput(inputId)?.files?.[0]
    if (file) formData.append(formKey, file)
  }
  return formData
}

function BrandImages({ identity }: { identity: SystemIdentity }) {
  return (
    <div className="grid grid-cols-3 gap-4">
      {brandImages.map(({ inputId, urlKey, label, size }) => (
        <div key={inputId}>
          <label htmlFor={inputId} className="text-xs text-cyber-green-dim uppercase tracking-wider block mb-2">{label}</label>
          {identity[urlKey] && (
            <img src={identity[urlKey]} alt={label} className={`${size} mb-2 border border-border rounded bg-bg-hover`} />
          )}
          <input id={inputId} type="file" accept="image/*" className="text-xs text-cyber-green-muted file:bg-bg-hover file:border file:border-border file:text-cyber-green file:px-2 file:py-1 file:text-xs file:font-mono file:mr-2 file:cursor-pointer" />
        </div>
      ))}
    </div>
  )
}

interface CompanyFieldsProps {
  identity: SystemIdentity
  onChange: (field: keyof SystemIdentity, value: string) => void
}

function CompanyFields({ identity, onChange }: CompanyFieldsProps) {
  const field = (label: string, key: (typeof textFields)[number]) => (
    <Input label={label} value={identity[key] || ""} onChange={(e) => onChange(key, e.target.value)} />
  )
  return (
    <div className="space-y-3">
      <div className="grid grid-cols-2 gap-3">
        {field("Company Name", "company_name")}
        {field("Short Name", "company_short_name")}
      </div>
      {field("Address", "company_address")}
      <div className="grid grid-cols-2 gap-3">
        {field("Phone", "company_phone")}
        {field("Email", "company_email")}
      </div>
      {field("Website", "company_website")}
      {field("Description", "company_description")}
    </div>
  )
}

export function SystemPage() {
  const [identity, setIdentity] = useState<SystemIdentity>({})
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [phoneRegion, setPhoneRegion] = useState("")
  const [savingRegion, setSavingRegion] = useState(false)
  const isAdmin = useAuthStore((state) => state.user?.role === "admin")

  useEffect(() => {
    const fetch = async () => {
      try {
        const res = await api.get<ApiResponse<SystemIdentity>>("/api/system/identity")
        if (res.data.success && res.data.data) {
          setIdentity(res.data.data)
        }
      } catch (err) {
        toast.error(apiFailure(err, "Failed to load the system identity").message)
      } finally { setLoading(false) }
    }
    fetch()
  }, [])

  useEffect(() => {
    const fetchPhoneConfig = async () => {
      try {
        const res = await api.get<ApiResponse<PhoneConfig>>("/api/system/phone-config")
        setPhoneRegion(res.data.data?.defaultRegion ?? "")
      } catch (err) {
        toast.error(apiFailure(err, "Failed to load the phone configuration").message)
      }
    }
    fetchPhoneConfig()
  }, [])

  const handlePhoneRegionSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setSavingRegion(true)

    try {
      const res = await api.post<ApiResponse>("/api/system/phone-config", {
        default_region: phoneRegion,
      })
      if (!res.data.success) {
        toast.error(res.data.message)
        return
      }
      // Open phone fields read the region from a module-scope value, so refresh
      // it here instead of asking the operator to reload the page.
      await reloadSystemRegion()
      toast.success("Default phone country updated")
    } catch (err) {
      toast.error(apiFailure(err, "Failed to update the default phone country").message)
    } finally {
      setSavingRegion(false)
    }
  }

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setSaving(true)

    try {
      const res = await api.post<ApiResponse<SystemIdentity>>("/api/system/identity", identityForm(identity), {
        headers: { "Content-Type": "multipart/form-data" },
      })
      const saved = res.data.data
      if (res.data.success && saved) {
        // Take over only the images, so text typed during the upload stays.
        setIdentity((prev) => ({
          ...prev,
          ico_url: saved.ico_url,
          logo_url: saved.logo_url,
          second_logo_url: saved.second_logo_url,
        }))
        for (const { inputId } of brandImages) {
          const input = fileInput(inputId)
          if (input) input.value = ""
        }
        toast.success("System identity updated")
      } else {
        toast.error(res.data.message)
      }
    } catch (err) {
      toast.error(apiFailure(err, "Failed to update system identity").message)
    } finally {
      setSaving(false)
    }
  }

  const update = (field: keyof SystemIdentity, value: string) => {
    setIdentity((prev) => ({ ...prev, [field]: value }))
  }

  if (loading) {
    return (
      <div>
        <h2 className="text-xl font-bold mb-6 text-cyber-green">System Settings</h2>
        <Card className="animate-pulse"><div className="h-60 bg-bg-hover rounded" /></Card>
      </div>
    )
  }

  return (
    <div className="max-w-2xl">
      <h2 className="text-xl font-bold mb-6 text-cyber-green flex items-center gap-2">
        <Settings size={20} /> System Settings
      </h2>

      <form onSubmit={handleSubmit}>
        {/* Company Info */}
        <Card className="mb-6">
          <div className="flex items-center gap-2 mb-4">
            <Building2 size={16} className="text-cyber-green-dim" />
            <h3 className="text-sm font-bold text-cyber-green-dim uppercase tracking-wider">
              Company Identity
            </h3>
          </div>
          <CompanyFields identity={identity} onChange={update} />
        </Card>

        {/* Branding */}
        <Card className="mb-6">
          <div className="flex items-center gap-2 mb-4">
            <Upload size={16} className="text-cyber-green-dim" />
            <h3 className="text-sm font-bold text-cyber-green-dim uppercase tracking-wider">
              Branding
            </h3>
          </div>
          <BrandImages identity={identity} />
        </Card>

        <Button type="submit" loading={saving} size="lg">
          Save System Identity
        </Button>
      </form>

      {isAdmin && (
        <form onSubmit={handlePhoneRegionSubmit} className="mt-6">
          <Card className="mb-6">
            <div className="flex items-center gap-2 mb-4">
              <Phone size={16} className="text-cyber-green-dim" />
              <h3 className="text-sm font-bold text-cyber-green-dim uppercase tracking-wider">
                Phone Numbers
              </h3>
            </div>
            <CountrySelect
              label="Default Phone Country"
              value={phoneRegion}
              onChange={setPhoneRegion}
              emptyLabel="No default (every number needs a country code)"
              disabled={savingRegion}
            />
            <p className="mt-2 text-xs text-cyber-green-muted">
              Phone fields preselect this country, and a number typed without a country
              code is read as a number of this country. A user can override it on their
              own profile page.
            </p>
          </Card>

          <Button type="submit" loading={savingRegion} size="lg">
            Save Phone Settings
          </Button>
        </form>
      )}

      {isAdmin && <SSOSettings />}
      {isAdmin && <MCPSettings />}
    </div>
  )
}
