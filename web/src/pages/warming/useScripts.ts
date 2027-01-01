import { useCallback, useState } from "react"
import toast from "react-hot-toast"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import type { ApiResponse, WarmingScript } from "../../lib/types"
import { useScriptLines } from "./useScriptLines"

/** Holds the scripts, the form for a new script and the edit form. */
export function useScripts() {
  const [scripts, setScripts] = useState<WarmingScript[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")
  const [showCreate, setShowCreate] = useState(false)
  const [newScript, setNewScript] = useState({ title: "", description: "", category: "casual" })
  const [selectedScript, setSelectedScript] = useState<WarmingScript | null>(null)
  const [editScript, setEditScript] = useState({ title: "", description: "", category: "" })
  const [saving, setSaving] = useState(false)
  const lines = useScriptLines(scripts)

  const fetchScripts = useCallback(async () => {
    setLoading(true)
    try {
      const res = await api.get<ApiResponse<{ scripts: WarmingScript[]; total: number }>>("/api/warming/scripts?q=&category=")
      if (res.data.success && res.data.data) setScripts(res.data.data.scripts || [])
      setError("")
    } catch (err) { setError(apiFailure(err, "Failed to load the scripts").message) } finally { setLoading(false) }
  }, [])

  const createScript = async () => {
    try { await api.post("/api/warming/scripts", newScript); toast.success("Created"); setShowCreate(false); setNewScript({ title: "", description: "", category: "casual" }); fetchScripts() }
    catch (err) { toast.error(apiFailure(err, "Failed to create the script").message) }
  }
  const deleteScript = async (id: number) => {
    if (!confirm("Delete script?")) return
    try { await api.delete(`/api/warming/scripts/${id}`); toast.success("Deleted"); if (lines.expandedScript === id) lines.closeLines(); if (selectedScript?.id === id) setSelectedScript(null); fetchScripts() }
    catch (err) { toast.error(apiFailure(err, "Failed to delete the script").message) }
  }
  const selectScript = (script: WarmingScript) => {
    setSelectedScript(script)
    setEditScript({ title: script.title, description: script.description, category: script.category })
  }
  const saveScript = async () => {
    if (!selectedScript) return
    setSaving(true)
    try {
      await api.put(`/api/warming/scripts/${selectedScript.id}`, editScript)
      toast.success("Script updated"); fetchScripts()
    } catch (err) { toast.error(apiFailure(err, "Failed to update the script").message) } finally { setSaving(false) }
  }

  return {
    scripts, loading, error, fetchScripts, lines,
    showCreate, setShowCreate, newScript, setNewScript, createScript, deleteScript,
    selectedScript, selectScript, closeScript: () => setSelectedScript(null),
    editScript, setEditScript, saving, saveScript,
  }
}

export type Scripts = ReturnType<typeof useScripts>
