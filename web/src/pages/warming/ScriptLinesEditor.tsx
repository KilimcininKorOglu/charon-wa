import { ArrowDown, ArrowUp, Check, Edit3, LayoutTemplate, Plus, Trash2, X } from "lucide-react"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import type { WarmingScriptLine } from "../../lib/types"
import type { ScriptLines } from "./useScriptLines"

interface LineProps {
  line: WarmingScriptLine
  editor: ScriptLines
}

function LineEdit({ line, editor }: LineProps) {
  return (
    <>
      <input value={editor.editContent} onChange={(e) => editor.setEditContent(e.target.value)}
        className="flex-1 bg-bg-input border border-cyber-green/30 text-cyber-green px-2 py-0.5 text-xs font-mono" autoFocus />
      <button onClick={() => editor.saveLine(line)} className="text-cyber-green cursor-pointer" title="Save"><Check size={12} /></button>
      <button onClick={editor.cancelEdit} className="text-cyber-green-muted cursor-pointer" title="Cancel"><X size={12} /></button>
    </>
  )
}

function LineView({ line, index, editor }: LineProps & { index: number }) {
  return (
    <>
      <span className="flex-1 text-cyber-green truncate">{line.messageContent}</span>
      <div className="hidden group-hover:flex items-center gap-0.5">
        <button onClick={() => editor.reorderLine(line.id, "up")} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer" disabled={index === 0} title="Move up"><ArrowUp size={11} /></button>
        <button onClick={() => editor.reorderLine(line.id, "down")} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer" disabled={index === editor.lines.length - 1} title="Move down"><ArrowDown size={11} /></button>
        <button onClick={() => editor.startEdit(line)} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer" title="Edit"><Edit3 size={11} /></button>
        <button onClick={() => editor.deleteLine(line.id)} className="text-cyber-danger/50 hover:text-cyber-danger cursor-pointer" title="Delete"><Trash2 size={11} /></button>
      </div>
    </>
  )
}

function LineList({ editor }: { editor: ScriptLines }) {
  if (editor.loading) return <p className="text-cyber-green-muted text-xs">Loading lines...</p>
  if (editor.lines.length === 0) return <p className="text-cyber-green-muted text-xs mb-3">No dialog lines yet.</p>
  return (
    <div className="space-y-1 mb-3">{editor.lines.map((line, idx) => (
      <div key={line.id} className="flex items-center gap-2 text-xs bg-bg-hover px-2 py-1.5 group">
        <span className="text-cyber-green-muted w-6 shrink-0">#{line.sequenceOrder}</span>
        <Badge variant={line.actorRole === "ACTOR_A" ? "success" : "info"} className="shrink-0">{line.actorRole === "ACTOR_A" ? "A" : "B"}</Badge>
        {editor.editingLine === line.id ? <LineEdit line={line} editor={editor} /> : <LineView line={line} index={idx} editor={editor} />}
      </div>
    ))}</div>
  )
}

/** The dialog lines of the open script, with the fields that add new lines. */
export function ScriptLinesEditor({ editor }: { editor: ScriptLines }) {
  const { newLine, setNewLine, addLine } = editor
  return (
    <div className="mt-3 pt-3 border-t border-border">
      <LineList editor={editor} />

      <div className="flex gap-2 items-end">
        <select value={newLine.actorRole} onChange={(e) => setNewLine({ ...newLine, actorRole: e.target.value as "ACTOR_A" | "ACTOR_B" })}
          className="bg-bg-input border border-border text-cyber-green px-2 py-1.5 text-xs font-mono w-24">
          <option value="ACTOR_A">A</option><option value="ACTOR_B">B</option>
        </select>
        <input value={newLine.messageContent} onChange={(e) => setNewLine({ ...newLine, messageContent: e.target.value })}
          placeholder="Message content..." className="flex-1 bg-bg-input border border-border text-cyber-green px-2 py-1.5 text-xs font-mono focus:outline-none focus:border-cyber-green/50"
          onKeyDown={(e) => { if (e.key === "Enter") addLine() }} />
        <Button size="sm" onClick={addLine} disabled={!newLine.messageContent || editor.loading} title="Add the line"><Plus size={12} /></Button>
      </div>

      {/* The lines come from a template of the script's category */}
      <div className="flex gap-2 items-center mt-2">
        <Button size="sm" variant="outline" onClick={editor.generateLines}><LayoutTemplate size={12} className="mr-1" /> Generate from Template</Button>
        <input type="number" value={editor.genCount} onChange={(e) => editor.setGenCount(parseInt(e.target.value) || 5)} min={1} max={20}
          className="w-14 bg-bg-input border border-border text-cyber-green px-2 py-1.5 text-xs font-mono text-center" />
        <span className="text-[10px] text-cyber-green-muted">lines</span>
      </div>
    </div>
  )
}
