import { ArrowDown, ArrowUp, Check, Edit3, LayoutTemplate, Plus, Trash2, X } from "lucide-react"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { IconButton } from "../../components/ui/IconButton"
import { Input } from "../../components/ui/Input"
import { Select } from "../../components/ui/Select"
import type { WarmingScriptLine } from "../../lib/types"
import type { ScriptLines } from "./useScriptLines"

interface LineProps {
  line: WarmingScriptLine
  editor: ScriptLines
}

function LineEdit({ line, editor }: LineProps) {
  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Enter") editor.saveLine(line)
    if (e.key === "Escape") editor.cancelEdit()
  }
  return (
    <>
      <Input aria-label="Message" size="sm" value={editor.editContent} onChange={(e) => editor.setEditContent(e.target.value)} onKeyDown={handleKeyDown} className="flex-1 basis-40" autoFocus />
      <div className="flex">
        <IconButton onClick={() => editor.saveLine(line)} title="Save"><Check size={14} /></IconButton>
        <IconButton onClick={editor.cancelEdit} title="Cancel"><X size={14} /></IconButton>
      </div>
    </>
  )
}

function LineView({ line, index, editor }: LineProps & { index: number }) {
  return (
    <>
      <span className="flex-1 basis-40 min-w-0 text-cyber-green break-words">{line.messageContent}</span>
      <div className="flex">
        <IconButton onClick={() => editor.reorderLine(line.id, "up")} disabled={index === 0} title="Move up"><ArrowUp size={14} /></IconButton>
        <IconButton onClick={() => editor.reorderLine(line.id, "down")} disabled={index === editor.lines.length - 1} title="Move down"><ArrowDown size={14} /></IconButton>
        <IconButton onClick={() => editor.startEdit(line)} title="Edit"><Edit3 size={14} /></IconButton>
        <IconButton tone="danger" onClick={() => editor.deleteLine(line.id)} title="Delete"><Trash2 size={14} /></IconButton>
      </div>
    </>
  )
}

function LineList({ editor }: { editor: ScriptLines }) {
  if (editor.loading) return <p className="text-cyber-green-muted text-xs">Loading lines...</p>
  if (editor.lines.length === 0) return <p className="text-cyber-green-muted text-xs mb-3">No dialog lines yet.</p>
  return (
    <ol className="space-y-1 mb-3">{editor.lines.map((line, idx) => (
      <li key={line.id} className="flex flex-wrap items-center gap-2 text-xs bg-bg-hover px-2 py-1">
        <span className="text-cyber-green-muted">#{line.sequenceOrder}</span>
        <Badge variant={line.actorRole === "ACTOR_A" ? "success" : "info"} className="shrink-0">{line.actorRole === "ACTOR_A" ? "A" : "B"}</Badge>
        {editor.editingLine === line.id ? <LineEdit line={line} editor={editor} /> : <LineView line={line} index={idx} editor={editor} />}
      </li>
    ))}</ol>
  )
}

/** The dialog lines of the open script, with the fields that add new lines. */
export function ScriptLinesEditor({ editor }: { editor: ScriptLines }) {
  const { newLine, setNewLine, addLine } = editor
  return (
    <div className="mt-3 pt-3 border-t border-border space-y-3">
      <LineList editor={editor} />

      <div className="flex flex-wrap gap-2 items-end">
        <Select label="Actor" size="sm" value={newLine.actorRole} onChange={(e) => setNewLine({ ...newLine, actorRole: e.target.value as "ACTOR_A" | "ACTOR_B" })} className="w-20">
          <option value="ACTOR_A">A</option><option value="ACTOR_B">B</option>
        </Select>
        <Input label="Message" size="sm" value={newLine.messageContent} onChange={(e) => setNewLine({ ...newLine, messageContent: e.target.value })}
          className="flex-1 basis-40" onKeyDown={(e) => { if (e.key === "Enter") addLine() }} />
        <Button size="sm" onClick={addLine} disabled={!newLine.messageContent || editor.loading}><Plus size={12} className="mr-1" /> Add line</Button>
      </div>

      {/* The lines come from a template of the script's category */}
      <div className="flex flex-wrap gap-2 items-end">
        <Input label="Lines" size="sm" type="number" value={editor.genCount} onChange={(e) => editor.setGenCount(parseInt(e.target.value) || 5)} min={1} max={20} className="w-20" />
        <Button size="sm" variant="outline" onClick={editor.generateLines}><LayoutTemplate size={12} className="mr-1" /> Generate from Template</Button>
      </div>
    </div>
  )
}
