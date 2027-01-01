import { Edit3, Plus, RefreshCw, Save, Trash2 } from "lucide-react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { Input } from "../../components/ui/Input"
import type { WarmingTemplate } from "../../lib/types"
import { CreatePanel, FieldLabel, ListNotice, SidePanel } from "./shared"
import type { Templates } from "./useTemplates"

function TemplateCreator({ templates }: { templates: Templates }) {
  const { newTemplate, setNewTemplate } = templates
  return (
    <CreatePanel title="Create Template" onClose={() => templates.setShowCreate(false)}>
      <Input label="Name" value={newTemplate.name} onChange={(e) => setNewTemplate({ ...newTemplate, name: e.target.value })} />
      <Input label="Category" value={newTemplate.category} onChange={(e) => setNewTemplate({ ...newTemplate, category: e.target.value })} />
      <div>
        <FieldLabel>Structure (JSON)</FieldLabel>
        <textarea value={newTemplate.structure} onChange={(e) => setNewTemplate({ ...newTemplate, structure: e.target.value })}
          className="w-full bg-bg-input border border-border text-cyber-green px-3 py-2 text-xs font-mono focus:outline-none focus:border-cyber-green/50 h-48 resize-y" />
      </div>
      <Button onClick={templates.createTemplate} disabled={!newTemplate.name}>Create</Button>
    </CreatePanel>
  )
}

function TemplateCard({ template, templates }: { template: WarmingTemplate; templates: Templates }) {
  const { selectedTemplate, selectTemplate, deleteTemplate } = templates
  return (
    <div onClick={() => selectTemplate(template)} className="cursor-pointer">
      <Card className={`flex items-center justify-between transition-colors ${selectedTemplate?.id === template.id ? "border-cyber-green/30 bg-cyber-green/5" : "hover:bg-bg-hover"}`}>
        <div>
          <p className="text-sm font-bold text-cyber-green">{template.name}</p>
          <p className="text-xs text-cyber-green-muted mt-0.5"><Badge variant="muted">{template.category}</Badge></p>
        </div>
        <div className="flex items-center gap-1" onClick={(e) => e.stopPropagation()}>
          <Button variant="outline" size="sm" onClick={() => selectTemplate(template)} title="Edit"><Edit3 size={13} /></Button>
          <Button variant="danger" size="sm" onClick={() => deleteTemplate(template.id)} title="Delete"><Trash2 size={13} /></Button>
        </div>
      </Card>
    </div>
  )
}

function TemplateList({ templates }: { templates: Templates }) {
  if (templates.loading || templates.error || templates.templates.length === 0) return <ListNotice loading={templates.loading} error={templates.error} onRetry={templates.fetchTemplates} text="No templates yet." />
  return <div className="space-y-2">{templates.templates.map(t => <TemplateCard key={t.id} template={t} templates={templates} />)}</div>
}

function TemplateEditor({ templates }: { templates: Templates }) {
  const { editTemplate, setEditTemplate } = templates
  return (
    <SidePanel title="Edit Template" onClose={templates.closeTemplate}>
      <div className="space-y-3">
        <Input label="Name" value={editTemplate.name} onChange={(e) => setEditTemplate({ ...editTemplate, name: e.target.value })} />
        <Input label="Category" value={editTemplate.category} onChange={(e) => setEditTemplate({ ...editTemplate, category: e.target.value })} />
        <div>
          <FieldLabel>Structure (JSON)</FieldLabel>
          <textarea value={editTemplate.structure} onChange={(e) => setEditTemplate({ ...editTemplate, structure: e.target.value })}
            className="w-full bg-bg-input border border-border text-cyber-green px-2 py-1.5 text-xs font-mono focus:outline-none focus:border-cyber-green/50 h-32 resize-y" />
        </div>
        <Button onClick={templates.saveTemplate} loading={templates.saving} disabled={!editTemplate.name}>
          <Save size={12} className="mr-1" /> Save Changes
        </Button>
      </div>
    </SidePanel>
  )
}

export function TemplatesTab({ templates }: { templates: Templates }) {
  return (
    <div className="flex gap-4">
      <div className="flex-1 min-w-0">
        <div className="flex justify-end gap-2 mb-4">
          <Button variant="ghost" size="sm" onClick={templates.fetchTemplates}><RefreshCw size={14} className="mr-1.5" /> Refresh</Button>
          <Button size="sm" onClick={() => templates.setShowCreate(true)}><Plus size={14} className="mr-1.5" /> New Template</Button>
        </div>
        {templates.showCreate && <TemplateCreator templates={templates} />}
        <TemplateList templates={templates} />
      </div>
      {templates.selectedTemplate && <TemplateEditor templates={templates} />}
    </div>
  )
}
