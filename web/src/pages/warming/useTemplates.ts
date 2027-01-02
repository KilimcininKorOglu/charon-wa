import { useCallback, useState } from "react"
import toast from "react-hot-toast"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import { confirmAction } from "../../lib/confirm"
import { fetchAllPages } from "../../lib/pages"
import type { WarmingTemplate } from "../../lib/types"
import { defaultTemplate } from "./forms"

/** Holds the templates, the form for a new template and the edit form. */
export function useTemplates() {
  const [templates, setTemplates] = useState<WarmingTemplate[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")
  const [showCreate, setShowCreate] = useState(false)
  const [newTemplate, setNewTemplate] = useState(defaultTemplate)
  const [selectedTemplate, setSelectedTemplate] = useState<WarmingTemplate | null>(null)
  const [editTemplate, setEditTemplate] = useState({ name: "", category: "", structure: "{}" })
  const [saving, setSaving] = useState(false)

  const fetchTemplates = useCallback(async () => {
    setLoading(true)
    try {
      setTemplates(await fetchAllPages<WarmingTemplate>("/api/warming/templates", "templates"))
      setError("")
    } catch (err) { setError(apiFailure(err, "Failed to load the templates").message) } finally { setLoading(false) }
  }, [])

  const createTemplate = async () => {
    try {
      let structure = {}
      try { structure = JSON.parse(newTemplate.structure) } catch { toast.error("Invalid JSON"); return }
      await api.post("/api/warming/templates", { ...newTemplate, structure })
      toast.success("Created"); setShowCreate(false); setNewTemplate(defaultTemplate); fetchTemplates()
    } catch (err) { toast.error(apiFailure(err, "Failed to create the template").message) }
  }
  const deleteTemplate = async ({ id, name }: WarmingTemplate) => {
    if (!await confirmAction({ title: `Delete the template ${name}?`, action: "Delete the template" })) return
    try { await api.delete(`/api/warming/templates/${id}`); toast.success("Deleted"); if (selectedTemplate?.id === id) setSelectedTemplate(null); fetchTemplates() }
    catch (err) { toast.error(apiFailure(err, "Failed to delete the template").message) }
  }
  const selectTemplate = (t: WarmingTemplate) => {
    setSelectedTemplate(t)
    setEditTemplate({ name: t.name, category: t.category, structure: JSON.stringify(t.structure, null, 2) })
  }
  const saveTemplate = async () => {
    if (!selectedTemplate) return
    let structure: unknown
    try { structure = JSON.parse(editTemplate.structure) } catch { toast.error("Invalid JSON"); return }
    setSaving(true)
    try {
      await api.put(`/api/warming/templates/${selectedTemplate.id}`, { ...editTemplate, structure })
      toast.success("Template updated"); fetchTemplates()
    } catch (err) { toast.error(apiFailure(err, "Failed to update the template").message) } finally { setSaving(false) }
  }

  return {
    templates, loading, error, fetchTemplates,
    showCreate, setShowCreate, newTemplate, setNewTemplate, createTemplate, deleteTemplate,
    selectedTemplate, selectTemplate, closeTemplate: () => setSelectedTemplate(null),
    editTemplate, setEditTemplate, saving, saveTemplate,
  }
}

export type Templates = ReturnType<typeof useTemplates>
