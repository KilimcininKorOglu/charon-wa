import { Plus, Save, Trash2 } from "lucide-react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { CreatePanel } from "../../components/ui/CreatePanel"
import { DetailPanel, MasterDetail } from "../../components/ui/DetailPanel"
import { Input } from "../../components/ui/Input"
import { ListNotice } from "../../components/ui/ListNotice"
import { RefreshButton } from "../../components/ui/RefreshButton"
import { RowButton } from "../../components/ui/RowButton"
import { TextArea } from "../../components/ui/TextArea"
import type { WarmingTemplate } from "../../lib/types"
import type { Templates } from "./useTemplates"

interface TemplateForm { name: string; category: string; structure: string }

function TemplateFields({ form, onChange }: { form: TemplateForm; onChange: (form: TemplateForm) => void }) {
  return (
    <>
      <Input label="Name" value={form.name} onChange={(e) => onChange({ ...form, name: e.target.value })} />
      <Input label="Category" value={form.category} onChange={(e) => onChange({ ...form, category: e.target.value })} />
      <TextArea label="Structure (JSON)" value={form.structure} onChange={(e) => onChange({ ...form, structure: e.target.value })} className="h-48" />
    </>
  )
}

function TemplateCard({ template, templates }: { template: WarmingTemplate; templates: Templates }) {
  const selected = templates.selectedTemplate?.id === template.id
  return (
    <div onClick={() => templates.selectTemplate(template)} className="cursor-pointer">
      <Card className={`flex items-center justify-between gap-3 transition-colors ${selected ? "border-cyber-green/30 bg-cyber-green/5" : "hover:bg-bg-hover"}`}>
        <div className="flex flex-wrap items-center gap-2 min-w-0">
          <RowButton expanded={selected} className="text-sm font-bold break-words">{template.name}</RowButton>
          <Badge variant="muted">{template.category}</Badge>
        </div>
        <div onClick={(e) => e.stopPropagation()}>
          <Button variant="danger" size="sm" onClick={() => templates.deleteTemplate(template.id)} title="Delete"><Trash2 size={14} /></Button>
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
  return (
    <DetailPanel title="Edit Template" onClose={templates.closeTemplate}>
      <div className="space-y-3">
        <TemplateFields form={templates.editTemplate} onChange={templates.setEditTemplate} />
        <Button onClick={templates.saveTemplate} loading={templates.saving} disabled={!templates.editTemplate.name}>
          <Save size={12} className="mr-1" /> Save Changes
        </Button>
      </div>
    </DetailPanel>
  )
}

export function TemplatesTab({ templates }: { templates: Templates }) {
  return (
    <MasterDetail panel={templates.selectedTemplate && <TemplateEditor key={templates.selectedTemplate.id} templates={templates} />}>
      <div className="flex justify-end gap-2 mb-4">
        <RefreshButton onRefresh={templates.fetchTemplates} />
        <Button size="sm" onClick={() => templates.setShowCreate(true)}><Plus size={14} className="mr-1.5" /> New Template</Button>
      </div>
      {templates.showCreate && (
        <CreatePanel title="Create Template" onClose={() => templates.setShowCreate(false)}>
          <TemplateFields form={templates.newTemplate} onChange={templates.setNewTemplate} />
          <Button onClick={templates.createTemplate} disabled={!templates.newTemplate.name}>Create Template</Button>
        </CreatePanel>
      )}
      <TemplateList templates={templates} />
    </MasterDetail>
  )
}
