import { useEffect, useState, useCallback } from "react"
import { Flame, FileText, LayoutTemplate, ScrollText } from "lucide-react"
import { fetchAllInstances } from "../../lib/instances"
import type { Instance } from "../../lib/types"
import { LogsTab } from "./LogsTab"
import { RoomsTab } from "./RoomsTab"
import { ScriptsTab } from "./ScriptsTab"
import { TemplatesTab } from "./TemplatesTab"
import { useLogs } from "./useLogs"
import { useRooms } from "./useRooms"
import { useScripts } from "./useScripts"
import { useTemplates } from "./useTemplates"

const tabs = [
  { id: "rooms", label: "Rooms", icon: Flame },
  { id: "scripts", label: "Scripts", icon: ScrollText },
  { id: "templates", label: "Templates", icon: LayoutTemplate },
  { id: "logs", label: "Logs", icon: FileText },
] as const

type Tab = (typeof tabs)[number]["id"]

function useInstances() {
  const [instances, setInstances] = useState<Instance[]>([])
  const fetchInstances = useCallback(async () => {
    try {
      setInstances(await fetchAllInstances())
    } catch { /* */ }
  }, [])
  return { instances, fetchInstances }
}

export function WarmingPage() {
  const [tab, setTab] = useState<Tab>("rooms")
  const { instances, fetchInstances } = useInstances()

  // The state of every tab lives here, so an open form survives a change of the tab.
  const rooms = useRooms()
  const scripts = useScripts()
  const templates = useTemplates()
  const logs = useLogs()

  const { fetchRooms } = rooms
  const { fetchScripts } = scripts
  const { fetchTemplates } = templates
  const { fetchLogs } = logs
  useEffect(() => {
    if (tab === "rooms") { fetchRooms(); fetchInstances(); fetchScripts() }
    if (tab === "scripts") { fetchScripts(); fetchInstances() }
    if (tab === "templates") fetchTemplates()
    if (tab === "logs") { fetchLogs(); fetchRooms() }
  }, [tab, fetchRooms, fetchScripts, fetchTemplates, fetchLogs, fetchInstances])

  const showLogs = (roomId: string) => { logs.setRoomId(roomId); setTab("logs") }

  return (
    <div>
      <div className="flex items-center justify-between mb-6">
        <h2 className="text-xl font-bold text-cyber-green flex items-center gap-2"><Flame size={20} /> Warming System</h2>
      </div>

      <div className="flex gap-1 border-b border-border mb-6">
        {tabs.map(({ id, label, icon: Icon }) => (
          <button key={id} onClick={() => setTab(id)}
            className={`px-4 py-2 text-sm font-mono cursor-pointer border-b-2 transition-colors ${tab === id ? "border-cyber-green text-cyber-green" : "border-transparent text-cyber-green-muted hover:text-cyber-green"}`}>
            <Icon size={14} className="inline mr-1.5" />{label}
          </button>
        ))}
      </div>

      {tab === "rooms" && <RoomsTab rooms={rooms} instances={instances} scripts={scripts.scripts} onShowLogs={showLogs} />}
      {tab === "scripts" && <ScriptsTab scripts={scripts} />}
      {tab === "templates" && <TemplatesTab templates={templates} />}
      {tab === "logs" && <LogsTab logs={logs} rooms={rooms.rooms} />}
    </div>
  )
}
