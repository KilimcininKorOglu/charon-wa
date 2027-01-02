import { useState } from "react"
import { Save } from "lucide-react"
import toast from "react-hot-toast"
import { Button } from "../../components/ui/Button"
import { CheckField } from "../../components/ui/CheckField"
import { CreatePanel } from "../../components/ui/CreatePanel"
import { DetailPanel } from "../../components/ui/DetailPanel"
import { Input } from "../../components/ui/Input"
import { Select } from "../../components/ui/Select"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import type { ApiResponse, WorkerConfig } from "../../lib/types"

const emptyForm = {
  worker_name: "",
  circle: "",
  application: "*",
  message_type: "direct",
  interval_seconds: 10,
  interval_max_seconds: 30,
  enabled: true,
  allow_media: false,
  webhook_url: "",
}

interface SharedFields {
  message_type: string
  interval_seconds: number
  interval_max_seconds: number
}

/** The fields that the form for a new config and the form for a stored one have in common. */
function SendingFields({ form, onChange }: { form: SharedFields; onChange: (change: Partial<SharedFields>) => void }) {
  return (
    <>
      <Select label="Message Type" value={form.message_type} onChange={(e) => onChange({ message_type: e.target.value })}>
        <option value="direct">Direct</option>
        <option value="group">Group</option>
      </Select>
      <div className="grid grid-cols-2 gap-3">
        <Input label="Interval Min (s)" type="number" value={form.interval_seconds} onChange={(e) => onChange({ interval_seconds: parseInt(e.target.value) || 0 })} />
        <Input label="Interval Max (s)" type="number" value={form.interval_max_seconds} onChange={(e) => onChange({ interval_max_seconds: parseInt(e.target.value) || 0 })} />
      </div>
    </>
  )
}

interface ConfigCreatorProps {
  circles: string[]
  applications: string[]
  onClose: () => void
  onCreated: () => void
}

export function ConfigCreator({ circles, applications, onClose, onCreated }: ConfigCreatorProps) {
  const [form, setForm] = useState(emptyForm)
  const [creating, setCreating] = useState(false)

  const create = async () => {
    setCreating(true)
    try {
      const res = await api.post<ApiResponse>("/api/blast-outbox/configs", form)
      if (res.data.success) {
        toast.success("Worker config created")
        onCreated()
        onClose()
      } else {
        toast.error(res.data.message)
      }
    } catch (err) { toast.error(apiFailure(err, "Failed to create config").message) } finally { setCreating(false) }
  }

  return (
    <CreatePanel title="Create Worker Config" onClose={onClose}>
      <div className="grid sm:grid-cols-2 gap-3">
        <Input label="Worker Name" value={form.worker_name} onChange={(e) => setForm({ ...form, worker_name: e.target.value })} />
        <Select label="Circle" value={form.circle} onChange={(e) => setForm({ ...form, circle: e.target.value })}>
          <option value="">Select circle</option>
          {circles.map((c) => <option key={c} value={c}>{c}</option>)}
        </Select>
        <Select label="Application" value={form.application} onChange={(e) => setForm({ ...form, application: e.target.value })}>
          <option value="*">All (*)</option>
          {applications.map((a) => <option key={a} value={a}>{a}</option>)}
        </Select>
        <SendingFields form={form} onChange={(change) => setForm({ ...form, ...change })} />
        <Input label="Webhook URL (optional)" value={form.webhook_url} onChange={(e) => setForm({ ...form, webhook_url: e.target.value })} />
      </div>
      <CheckField checked={form.allow_media} onChange={(allow_media) => setForm({ ...form, allow_media })}>Allow Media</CheckField>
      <Button onClick={create} loading={creating} disabled={!form.worker_name || !form.circle}>Create Config</Button>
    </CreatePanel>
  )
}

interface ConfigEditorProps {
  config: WorkerConfig
  onClose: () => void
  onSaved: () => void
}

/** Edits a stored config. Give it the ID of the config as key. */
export function ConfigEditor({ config, onClose, onSaved }: ConfigEditorProps) {
  // Without enabled: only the button in the list changes whether a worker runs.
  const [form, setForm] = useState({
    worker_name: config.worker_name,
    circle: config.circle,
    application: config.application,
    message_type: config.message_type,
    interval_seconds: config.interval_seconds,
    interval_max_seconds: config.interval_max_seconds,
    allow_media: config.allow_media,
    webhook_url: config.webhook_url || "",
    webhook_secret: "",
  })
  const [saving, setSaving] = useState(false)

  const save = async () => {
    setSaving(true)
    try {
      // The API keeps the stored secret when the request omits it.
      const { webhook_secret, ...fields } = form
      await api.put(`/api/blast-outbox/configs/${config.id}`, webhook_secret ? form : fields)
      toast.success("Config updated")
      onSaved()
    } catch (err) { toast.error(apiFailure(err, "Failed to update").message) } finally { setSaving(false) }
  }

  return (
    <DetailPanel title="Edit Config" onClose={onClose}>
      <div className="space-y-3">
        <Input label="Worker Name" value={form.worker_name} onChange={(e) => setForm({ ...form, worker_name: e.target.value })} />
        <Input label="Circle" value={form.circle} onChange={(e) => setForm({ ...form, circle: e.target.value })} />
        <Input label="Application" value={form.application} onChange={(e) => setForm({ ...form, application: e.target.value })} placeholder="* for all" />
        <SendingFields form={form} onChange={(change) => setForm({ ...form, ...change })} />
        <CheckField checked={form.allow_media} onChange={(allow_media) => setForm({ ...form, allow_media })}>Allow Media</CheckField>
        <Input label="Webhook URL" value={form.webhook_url} onChange={(e) => setForm({ ...form, webhook_url: e.target.value })} placeholder="https://..." />
        <Input label="Webhook Secret" value={form.webhook_secret} onChange={(e) => setForm({ ...form, webhook_secret: e.target.value })} placeholder="Unchanged if empty" />
        <Button onClick={save} loading={saving}><Save size={12} className="mr-1" /> Save Changes</Button>
      </div>
    </DetailPanel>
  )
}
