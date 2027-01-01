import { ChevronDown, ChevronRight, Edit3, Plus, RefreshCw, Save, Trash2 } from "lucide-react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { Input } from "../../components/ui/Input"
import type { WarmingScript } from "../../lib/types"
import { ScriptLinesEditor } from "./ScriptLinesEditor"
import { CreatePanel, ListNotice, SidePanel } from "./shared"
import type { Scripts } from "./useScripts"

function ScriptCreator({ scripts }: { scripts: Scripts }) {
  const { newScript, setNewScript } = scripts
  return (
    <CreatePanel title="Create Script" onClose={() => scripts.setShowCreate(false)}>
      <Input label="Title" value={newScript.title} onChange={(e) => setNewScript({ ...newScript, title: e.target.value })} />
      <Input label="Description" value={newScript.description} onChange={(e) => setNewScript({ ...newScript, description: e.target.value })} />
      <Input label="Category" value={newScript.category} onChange={(e) => setNewScript({ ...newScript, category: e.target.value })} placeholder="casual, business, sales" />
      <Button onClick={scripts.createScript} disabled={!newScript.title}>Create</Button>
    </CreatePanel>
  )
}

function ScriptCard({ script, scripts }: { script: WarmingScript; scripts: Scripts }) {
  const { lines, selectedScript, selectScript, deleteScript } = scripts
  const expanded = lines.expandedScript === script.id
  return (
    <div>
      <Card className={`cursor-pointer transition-colors ${expanded ? "border-cyber-green/30" : ""} ${selectedScript?.id === script.id ? "bg-cyber-green/5" : ""}`}>
        <div className="flex items-center justify-between" onClick={() => lines.toggleScript(script.id)}>
          <div className="flex items-center gap-2">
            {expanded ? <ChevronDown size={14} className="text-cyber-green" /> : <ChevronRight size={14} className="text-cyber-green-muted" />}
            <p className="text-sm font-bold text-cyber-green">{script.title}</p>
            <Badge variant="muted">{script.category}</Badge>
          </div>
          <div className="flex items-center gap-1" onClick={(e) => e.stopPropagation()}>
            <Button variant="outline" size="sm" onClick={() => selectScript(script)} title="Edit"><Edit3 size={13} /></Button>
            <Button variant="danger" size="sm" onClick={() => deleteScript(script.id)} title="Delete"><Trash2 size={13} /></Button>
          </div>
        </div>
        {expanded && <ScriptLinesEditor editor={lines} />}
      </Card>
    </div>
  )
}

function ScriptList({ scripts }: { scripts: Scripts }) {
  if (scripts.loading || scripts.error || scripts.scripts.length === 0) return <ListNotice loading={scripts.loading} error={scripts.error} onRetry={scripts.fetchScripts} text="No scripts yet." />
  return <div className="space-y-2">{scripts.scripts.map(script => <ScriptCard key={script.id} script={script} scripts={scripts} />)}</div>
}

function ScriptEditor({ scripts }: { scripts: Scripts }) {
  const { editScript, setEditScript } = scripts
  return (
    <SidePanel title="Edit Script" onClose={scripts.closeScript}>
      <div className="space-y-3">
        <Input label="Title" value={editScript.title} onChange={(e) => setEditScript({ ...editScript, title: e.target.value })} />
        <Input label="Description" value={editScript.description} onChange={(e) => setEditScript({ ...editScript, description: e.target.value })} />
        <Input label="Category" value={editScript.category} onChange={(e) => setEditScript({ ...editScript, category: e.target.value })} />
        <Button onClick={scripts.saveScript} loading={scripts.saving} disabled={!editScript.title}>
          <Save size={12} className="mr-1" /> Save Changes
        </Button>
      </div>
    </SidePanel>
  )
}

export function ScriptsTab({ scripts }: { scripts: Scripts }) {
  return (
    <div className="flex gap-4">
      <div className="flex-1 min-w-0">
        <div className="flex justify-end gap-2 mb-4">
          <Button variant="ghost" size="sm" onClick={scripts.fetchScripts}><RefreshCw size={14} className="mr-1.5" /> Refresh</Button>
          <Button size="sm" onClick={() => scripts.setShowCreate(true)}><Plus size={14} className="mr-1.5" /> New Script</Button>
        </div>
        {scripts.showCreate && <ScriptCreator scripts={scripts} />}
        <ScriptList scripts={scripts} />
      </div>
      {scripts.selectedScript && <ScriptEditor scripts={scripts} />}
    </div>
  )
}
