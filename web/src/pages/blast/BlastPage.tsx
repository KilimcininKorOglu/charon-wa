import { useState } from "react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { MasterDetail } from "../../components/ui/DetailPanel"
import { ListNotice } from "../../components/ui/ListNotice"
import { LoadError } from "../../components/ui/LoadError"
import { PageHeader } from "../../components/ui/PageHeader"
import { RefreshButton } from "../../components/ui/RefreshButton"
import { RowButton } from "../../components/ui/RowButton"
import { Rocket, Plus, Trash2, ToggleLeft, ToggleRight } from "lucide-react"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import { confirmAction } from "../../lib/confirm"
import type { WorkerConfig } from "../../lib/types"
import { useAnswer } from "../../lib/useAnswer"
import toast from "react-hot-toast"
import { ConfigCreator, ConfigEditor } from "./ConfigForms"

function intervalText({ interval_seconds, interval_max_seconds }: WorkerConfig) {
  return interval_max_seconds > 0 ? `${interval_seconds}-${interval_max_seconds}s` : `${interval_seconds}s`
}

interface ConfigRowProps {
  config: WorkerConfig
  selected: boolean
  onSelect: () => void
  onToggle: () => void
  onDelete: () => void
}

function ConfigRow({ config, selected, onSelect, onToggle, onDelete }: ConfigRowProps) {
  const ToggleIcon = config.enabled ? ToggleRight : ToggleLeft
  return (
    <div onClick={onSelect} className="cursor-pointer">
      <Card className={`flex flex-wrap items-center justify-between gap-3 transition-colors ${selected ? "border-cyber-green/30 bg-cyber-green/5" : "hover:bg-bg-hover"}`}>
        <div className="flex-1 basis-56 min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <RowButton expanded={selected} className="text-sm font-bold break-words">{config.worker_name}</RowButton>
            <Badge variant={config.enabled ? "success" : "muted"}>{config.enabled ? "Enabled" : "Disabled"}</Badge>
            <Badge variant="info">{config.message_type}</Badge>
          </div>
          <p className="flex flex-wrap gap-x-4 text-xs text-cyber-green-muted mt-1">
            <span>Circle: {config.circle}</span>
            <span>App: {config.application || "*"}</span>
            <span>Interval: {intervalText(config)}</span>
            {config.allow_media && <span>Media allowed</span>}
          </p>
        </div>
        <div className="flex items-center gap-1.5 shrink-0" onClick={(e) => e.stopPropagation()}>
          <Button variant="outline" size="sm" onClick={onToggle}><ToggleIcon size={14} className="mr-1" /> {config.enabled ? "Disable" : "Enable"}</Button>
          <Button variant="danger" size="sm" onClick={onDelete} title="Delete"><Trash2 size={14} /></Button>
        </div>
      </Card>
    </div>
  )
}

/** The form for a new config. It needs the circles, so it says when they are missing. */
function Creator({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const circles = useAnswer<string[]>("/api/blast-outbox/available-circles", "Failed to load the circles")
  const applications = useAnswer<string[]>("/api/blast-outbox/available-applications", "Failed to load the applications")
  const failed = [circles, applications].find((list) => list.error)
  if (failed) return <Card className="mb-4"><LoadError message={failed.error} onRetry={failed.reload} /></Card>
  return <ConfigCreator circles={circles.data ?? []} applications={applications.data ?? []} onClose={onClose} onCreated={onCreated} />
}

export function BlastPage() {
  const { data, error, loading, reload } = useAnswer<WorkerConfig[]>("/api/blast-outbox/configs", "Failed to load the worker configs")
  const configs = data ?? []
  const [showCreate, setShowCreate] = useState(false)
  const [selectedId, setSelectedId] = useState(0)
  const selected = configs.find((config) => config.id === selectedId)

  const handleToggle = async ({ id, enabled }: WorkerConfig) => {
    try {
      await api.post(`/api/blast-outbox/configs/${id}/toggle`, { enabled: !enabled })
      toast.success(enabled ? "Config disabled" : "Config enabled")
      reload()
    } catch (err) { toast.error(apiFailure(err, enabled ? "Failed to disable" : "Failed to enable").message) }
  }

  const handleDelete = async (config: WorkerConfig) => {
    if (!await confirmAction({ title: `Delete the worker config ${config.worker_name}?`, action: "Delete the config" })) return
    try {
      await api.delete(`/api/blast-outbox/configs/${config.id}`)
      toast.success("Config deleted")
      reload()
    } catch (err) { toast.error(apiFailure(err, "Failed to delete").message) }
  }

  return (
    <MasterDetail panel={selected && <ConfigEditor key={selected.id} config={selected} onClose={() => setSelectedId(0)} onSaved={reload} />}>
      <PageHeader title="Blast Outbox" icon={<Rocket size={20} />}>
        <RefreshButton onRefresh={reload} />
        <Button size="sm" onClick={() => setShowCreate(true)}><Plus size={14} className="mr-1.5" /> New Config</Button>
      </PageHeader>

      {showCreate && <Creator onClose={() => setShowCreate(false)} onCreated={reload} />}

      {configs.length === 0
        ? <ListNotice loading={loading} error={error} onRetry={reload} text="No worker configs. Create one to start blast messaging." />
        : (
          <div className="space-y-2">
            {configs.map((config) => (
              <ConfigRow key={config.id} config={config} selected={selectedId === config.id} onSelect={() => setSelectedId(config.id)}
                onToggle={() => handleToggle(config)} onDelete={() => handleDelete(config)} />
            ))}
          </div>
        )}
    </MasterDetail>
  )
}
