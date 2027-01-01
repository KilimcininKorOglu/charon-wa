import { useState } from "react"
import { Webhook } from "lucide-react"
import toast from "react-hot-toast"
import { Button } from "../../components/ui/Button"
import { Input } from "../../components/ui/Input"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import type { ApiResponse, Instance } from "../../lib/types"

interface WebhookFormProps {
  instance: Instance
  /** Called with the stored URL after a change; it is empty after a removal. */
  onChange: (instanceId: string, webhookUrl: string) => void
}

/** Shows, sets and removes the webhook of one instance. Give it the instance ID as key. */
export function WebhookForm({ instance, onChange }: WebhookFormProps) {
  const [url, setUrl] = useState(instance.webhookUrl)
  const [secret, setSecret] = useState("")
  const [saving, setSaving] = useState(false)

  const store = async (newUrl: string, success: string) => {
    setSaving(true)
    try {
      const res = await api.post<ApiResponse<{ secret: string }>>(`/api/instances/${instance.instanceId}/webhook-setconfig`, {
        url: newUrl,
        secret: secret || undefined,
      })
      setUrl(newUrl)
      setSecret(res.data.data?.secret ?? "")
      onChange(instance.instanceId, newUrl)
      toast.success(success)
    } catch (err) { toast.error(apiFailure(err, "Failed to change the webhook").message) } finally { setSaving(false) }
  }

  const remove = () => {
    if (confirm(`Remove the webhook of instance ${instance.instanceId}?`)) store("", "Webhook removed")
  }

  return (
    <div className="space-y-3">
      <div className="flex items-center gap-1.5">
        <Webhook size={12} className="text-cyber-green-dim" />
        <h4 className="text-xs font-bold text-cyber-green-dim uppercase tracking-wider">Webhook</h4>
      </div>
      <Input label="Webhook URL" value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://your-app.com/webhook" />
      <Input label="Secret (optional)" value={secret} onChange={(e) => setSecret(e.target.value)} placeholder="Auto-generated if empty" />
      <div className="flex gap-2">
        <Button size="sm" variant="outline" onClick={() => store(url, "Webhook configured")} loading={saving} disabled={!url}>
          <Webhook size={12} className="mr-1" /> Configure
        </Button>
        {instance.webhookUrl && (
          <Button size="sm" variant="danger" onClick={remove} disabled={saving}>Remove webhook</Button>
        )}
      </div>
    </div>
  )
}
