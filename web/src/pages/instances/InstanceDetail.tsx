import { useState } from "react"
import { RefreshCw, Save, Smartphone } from "lucide-react"
import toast from "react-hot-toast"
import { Badge } from "../../components/ui/Badge"
import { Button } from "../../components/ui/Button"
import { CheckField } from "../../components/ui/CheckField"
import { DetailPanel } from "../../components/ui/DetailPanel"
import { IconButton } from "../../components/ui/IconButton"
import { Input } from "../../components/ui/Input"
import { LoadError } from "../../components/ui/LoadError"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import { formatPhoneDisplay } from "../../lib/phone"
import type { ApiResponse, DeviceInfo, Instance } from "../../lib/types"
import { useAnswer } from "../../lib/useAnswer"
import { WebhookForm } from "./WebhookForm"

export function InstanceStatus({ instance }: { instance: Instance }) {
  if (instance.isConnected) return <Badge variant="success">Connected</Badge>
  if (instance.status === "logged_out") return <Badge variant="danger">Logged Out</Badge>
  return <Badge variant="warning">Disconnected</Badge>
}

interface InstanceProps {
  instance: Instance
  /** Called with the values that the server now has. */
  onChange: (instanceId: string, change: Partial<Instance>) => void
}

function Status({ instance, onChange }: InstanceProps) {
  const [checking, setChecking] = useState(false)

  const check = async () => {
    setChecking(true)
    try {
      const res = await api.get<ApiResponse<{ isConnected: boolean }>>(`/api/status/${instance.instanceId}`)
      if (res.data.data) {
        const { isConnected } = res.data.data
        onChange(instance.instanceId, { isConnected })
        toast.success(isConnected ? "Connected" : "Disconnected")
      }
    } catch (err) { toast.error(apiFailure(err, "Failed to check status").message) } finally { setChecking(false) }
  }

  return (
    <div className="space-y-2 text-xs mb-4 pb-4 border-b border-border">
      <div>
        <span className="text-cyber-green-muted">ID: </span>
        <span className="text-cyber-green break-all">{instance.instanceId}</span>
      </div>
      <div className="flex items-center gap-2">
        <span className="text-cyber-green-muted">Status: </span>
        <InstanceStatus instance={instance} />
        <IconButton onClick={check} disabled={checking} title="Refresh status" className="ml-auto">
          <RefreshCw size={14} className={checking ? "animate-spin" : ""} />
        </IconButton>
      </div>
      {instance.phoneNumber && (
        <div>
          <span className="text-cyber-green-muted">Phone: </span>
          <span className="text-cyber-green" title={instance.phoneNumber}>{formatPhoneDisplay(instance.phoneNumber)}</span>
        </div>
      )}
    </div>
  )
}

function Device({ instance }: { instance: Instance }) {
  const { data: device, error, reload } = useAnswer<DeviceInfo>(instance.isConnected ? `/api/info-device/${instance.instanceId}` : "", "Failed to load the device info")
  if (error) return <LoadError message={error} onRetry={reload} />
  if (!device) return null
  return (
    <div className="space-y-2 text-xs mb-4 pb-4 border-b border-border">
      <h3 className="flex items-center gap-1.5 text-cyber-green-dim font-bold uppercase tracking-wider"><Smartphone size={12} /> Device Info</h3>
      <div>
        <span className="text-cyber-green-muted">JID: </span>
        <span className="text-cyber-green break-all">{device.jid}</span>
      </div>
      <div>
        <span className="text-cyber-green-muted">Phone: </span>
        <span className="text-cyber-green" title={device.phoneNumber}>{formatPhoneDisplay(device.phoneNumber)}</span>
      </div>
    </div>
  )
}

function EditForm({ instance, onChange }: InstanceProps) {
  const [form, setForm] = useState({ circle: instance.circle || "", description: instance.description || "", used: instance.used })
  const [saving, setSaving] = useState(false)

  const save = async () => {
    setSaving(true)
    try {
      await api.patch(`/api/instances/${instance.instanceId}`, form)
      onChange(instance.instanceId, form)
      toast.success("Instance updated")
    } catch (err) { toast.error(apiFailure(err, "Failed to update").message) } finally { setSaving(false) }
  }

  return (
    <div className="space-y-3 mb-4 pb-4 border-b border-border">
      <h3 className="text-xs font-bold text-cyber-green-dim uppercase tracking-wider">Edit</h3>
      <Input label="Circle" value={form.circle} onChange={(e) => setForm({ ...form, circle: e.target.value })} />
      <Input label="Description" value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} />
      <CheckField checked={form.used} onChange={(used) => setForm({ ...form, used })}>Use for queued messages</CheckField>
      <Button size="sm" onClick={save} loading={saving}><Save size={12} className="mr-1" /> Save</Button>
    </div>
  )
}

/** Shows and edits one instance. Give it the instance ID as key. */
export function InstanceDetail({ instance, onChange, onClose }: InstanceProps & { onClose: () => void }) {
  return (
    <DetailPanel title="Instance Detail" onClose={onClose}>
      <Status instance={instance} onChange={onChange} />
      <Device instance={instance} />
      <EditForm instance={instance} onChange={onChange} />
      <WebhookForm instance={instance} onChange={(id, webhookUrl) => onChange(id, { webhookUrl })} />
    </DetailPanel>
  )
}
