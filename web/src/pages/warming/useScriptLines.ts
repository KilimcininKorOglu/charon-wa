import { useCallback, useState } from "react"
import toast from "react-hot-toast"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import type { ApiResponse, WarmingScript, WarmingScriptLine } from "../../lib/types"

const emptyLine = { actorRole: "ACTOR_A" as "ACTOR_A" | "ACTOR_B", messageContent: "", typingDurationSec: 2 }

/** Holds the dialog lines of the one script that is open in the list. */
export function useScriptLines(scripts: WarmingScript[]) {
  const [expandedScript, setExpandedScript] = useState<number | null>(null)
  const [lines, setLines] = useState<WarmingScriptLine[]>([])
  const [loading, setLoading] = useState(false)
  const [newLine, setNewLine] = useState(emptyLine)
  const [editingLine, setEditingLine] = useState<number | null>(null)
  const [editContent, setEditContent] = useState("")
  const [genCount, setGenCount] = useState(5)

  const fetchLines = useCallback(async (scriptId: number) => {
    setLoading(true)
    try {
      const res = await api.get<ApiResponse<{ lines: WarmingScriptLine[]; total: number }>>(`/api/warming/scripts/${scriptId}/lines`)
      if (res.data.success && res.data.data) setLines(res.data.data.lines || [])
    } catch (err) { setLines([]); toast.error(apiFailure(err, "Failed to load the lines").message) } finally { setLoading(false) }
  }, [])

  const toggleScript = (id: number) => {
    if (expandedScript === id) { setExpandedScript(null) } else { setExpandedScript(id); fetchLines(id) }
  }

  const addLine = async () => {
    // The order of the new line is known only after the lines arrived.
    if (!expandedScript || !newLine.messageContent || loading) return
    try {
      await api.post(`/api/warming/scripts/${expandedScript}/lines`, { ...newLine, sequenceOrder: Math.max(0, ...lines.map((l) => l.sequenceOrder)) + 1 })
      toast.success("Line added"); setNewLine(emptyLine); fetchLines(expandedScript)
    } catch (err) { toast.error(apiFailure(err, "Failed to add the line").message) }
  }
  const deleteLine = async (lineId: number) => {
    if (!expandedScript) return
    try { await api.delete(`/api/warming/scripts/${expandedScript}/lines/${lineId}`); toast.success("Deleted"); fetchLines(expandedScript) }
    catch (err) { toast.error(apiFailure(err, "Failed to delete the line").message) }
  }
  const startEdit = (line: WarmingScriptLine) => { setEditingLine(line.id); setEditContent(line.messageContent) }
  const saveLine = async (line: WarmingScriptLine) => {
    if (!expandedScript) return
    // The API replaces the whole line, so the unchanged fields go along.
    const { sequenceOrder, actorRole, typingDurationSec } = line
    try { await api.put(`/api/warming/scripts/${expandedScript}/lines/${line.id}`, { sequenceOrder, actorRole, typingDurationSec, messageContent: editContent }); toast.success("Updated"); setEditingLine(null); fetchLines(expandedScript) }
    catch (err) { toast.error(apiFailure(err, "Failed to update the line").message) }
  }
  const generateLines = async () => {
    if (!expandedScript) return
    const script = scripts.find(s => s.id === expandedScript)
    try {
      const res = await api.post<ApiResponse>(`/api/warming/scripts/${expandedScript}/lines/generate`, { lineCount: genCount, category: script?.category || "casual" })
      if (res.data.success) { toast.success("Lines generated"); fetchLines(expandedScript) }
      else toast.error(res.data.message)
    } catch (err) { toast.error(apiFailure(err, "Failed to generate the lines").message) }
  }
  const reorderLine = async (lineId: number, direction: "up" | "down") => {
    if (!expandedScript) return
    const idx = lines.findIndex(l => l.id === lineId)
    if ((direction === "up" && idx <= 0) || (direction === "down" && idx >= lines.length - 1)) return
    const swapIdx = direction === "up" ? idx - 1 : idx + 1
    const reordered = lines.map((l, i) => {
      if (i === idx) return { id: l.id, sequenceOrder: swapIdx + 1 }
      if (i === swapIdx) return { id: l.id, sequenceOrder: idx + 1 }
      return { id: l.id, sequenceOrder: i + 1 }
    })
    try { await api.put(`/api/warming/scripts/${expandedScript}/lines/reorder`, { lines: reordered }); fetchLines(expandedScript) }
    catch (err) { toast.error(apiFailure(err, "Failed to reorder the lines").message) }
  }

  return {
    expandedScript, toggleScript, closeLines: () => setExpandedScript(null),
    lines, loading,
    newLine, setNewLine, addLine, deleteLine, reorderLine,
    editingLine, startEdit, cancelEdit: () => setEditingLine(null), editContent, setEditContent, saveLine,
    genCount, setGenCount, generateLines,
  }
}

export type ScriptLines = ReturnType<typeof useScriptLines>
