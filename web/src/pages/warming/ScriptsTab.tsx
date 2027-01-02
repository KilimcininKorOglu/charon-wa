import { ChevronDown, ChevronRight, Edit3, Plus, Save, Trash2 } from "lucide-react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { CreatePanel } from "../../components/ui/CreatePanel"
import { DetailPanel, MasterDetail } from "../../components/ui/DetailPanel"
import { Input } from "../../components/ui/Input"
import { ListNotice } from "../../components/ui/ListNotice"
import { RefreshButton } from "../../components/ui/RefreshButton"
import { RowButton } from "../../components/ui/RowButton"
import type { WarmingScript } from "../../lib/types"
import { ScriptLinesEditor } from "./ScriptLinesEditor"
import type { Scripts } from "./useScripts"

interface ScriptForm { title: string; description: string; category: string }

function ScriptFields({ form, onChange }: { form: ScriptForm; onChange: (form: ScriptForm) => void }) {
  return (
    <>
      <Input label="Title" value={form.title} onChange={(e) => onChange({ ...form, title: e.target.value })} />
      <Input label="Description" value={form.description} onChange={(e) => onChange({ ...form, description: e.target.value })} />
      <Input label="Category" value={form.category} onChange={(e) => onChange({ ...form, category: e.target.value })} placeholder="casual, business, sales" />
    </>
  )
}

function ScriptCard({ script, scripts }: { script: WarmingScript; scripts: Scripts }) {
  const { lines, selectedScript, selectScript, deleteScript } = scripts
  const expanded = lines.expandedScript === script.id
  const Chevron = expanded ? ChevronDown : ChevronRight
  return (
    <Card className={`transition-colors ${expanded ? "border-cyber-green/30" : ""} ${selectedScript?.id === script.id ? "bg-cyber-green/5" : ""}`}>
      <div className="flex flex-wrap items-center justify-between gap-3 cursor-pointer" onClick={() => lines.toggleScript(script.id)}>
        <div className="flex items-center gap-2 min-w-0 flex-1 basis-48">
          <Chevron size={14} className="text-cyber-green-muted shrink-0" />
          <RowButton expanded={expanded} className="text-sm font-bold break-words min-w-0">{script.title}</RowButton>
          <Badge variant="muted">{script.category}</Badge>
        </div>
        <div className="flex items-center gap-1" onClick={(e) => e.stopPropagation()}>
          <Button variant="outline" size="sm" onClick={() => selectScript(script)} title="Edit"><Edit3 size={14} /></Button>
          <Button variant="danger" size="sm" onClick={() => deleteScript(script.id)} title="Delete"><Trash2 size={14} /></Button>
        </div>
      </div>
      {expanded && <ScriptLinesEditor editor={lines} />}
    </Card>
  )
}

function ScriptList({ scripts }: { scripts: Scripts }) {
  if (scripts.loading || scripts.error || scripts.scripts.length === 0) return <ListNotice loading={scripts.loading} error={scripts.error} onRetry={scripts.fetchScripts} text="No scripts yet." />
  return <div className="space-y-2">{scripts.scripts.map(script => <ScriptCard key={script.id} script={script} scripts={scripts} />)}</div>
}

function ScriptEditor({ scripts }: { scripts: Scripts }) {
  return (
    <DetailPanel title="Edit Script" onClose={scripts.closeScript}>
      <div className="space-y-3">
        <ScriptFields form={scripts.editScript} onChange={scripts.setEditScript} />
        <Button onClick={scripts.saveScript} loading={scripts.saving} disabled={!scripts.editScript.title}>
          <Save size={12} className="mr-1" /> Save Changes
        </Button>
      </div>
    </DetailPanel>
  )
}

export function ScriptsTab({ scripts }: { scripts: Scripts }) {
  return (
    <MasterDetail panel={scripts.selectedScript && <ScriptEditor key={scripts.selectedScript.id} scripts={scripts} />}>
      <div className="flex justify-end gap-2 mb-4">
        <RefreshButton onRefresh={scripts.fetchScripts} />
        <Button size="sm" onClick={() => scripts.setShowCreate(true)}><Plus size={14} className="mr-1.5" /> New Script</Button>
      </div>
      {scripts.showCreate && (
        <CreatePanel title="Create Script" onClose={() => scripts.setShowCreate(false)}>
          <ScriptFields form={scripts.newScript} onChange={scripts.setNewScript} />
          <Button onClick={scripts.createScript} disabled={!scripts.newScript.title}>Create Script</Button>
        </CreatePanel>
      )}
      <ScriptList scripts={scripts} />
    </MasterDetail>
  )
}
