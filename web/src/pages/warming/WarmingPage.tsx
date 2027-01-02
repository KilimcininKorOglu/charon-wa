import { useEffect, useState, useCallback } from "react"
import { Link } from "react-router-dom"
import { Flame, FileText, LayoutTemplate, ScrollText } from "lucide-react"
import toast from "react-hot-toast"
import { PageHeader } from "../../components/ui/PageHeader"
import { apiFailure } from "../../lib/apiError"
import { fetchAllInstances } from "../../lib/instances"
import { useFilters } from "../../lib/query"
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

function TabLinks({ current }: { current: Tab }) {
  return (
    <nav aria-label="Warming" className="flex flex-wrap gap-1 border-b border-border mb-6">
      {tabs.map(({ id, label, icon: Icon }) => (
        <Link key={id} to={`?tab=${id}`} replace aria-current={current === id ? "page" : undefined}
          className={`inline-flex items-center px-3 sm:px-4 py-2 pointer-coarse:min-h-11 text-sm border-b-2 transition-colors ${current === id ? "border-cyber-green text-cyber-green" : "border-transparent text-cyber-green-muted hover:text-cyber-green"}`}>
          <Icon size={14} className="mr-1.5 max-sm:hidden" />{label}
        </Link>
      ))}
    </nav>
  )
}

function useInstances() {
  const [instances, setInstances] = useState<Instance[]>([])
  const fetchInstances = useCallback(async () => {
    try {
      setInstances(await fetchAllInstances())
    } catch (err) { toast.error(apiFailure(err, "Failed to load the instances").message) }
  }, [])
  return { instances, fetchInstances }
}

export function WarmingPage() {
  const [filters, changeFilters] = useFilters()
  const tab = tabs.find(({ id }) => id === filters.get("tab"))?.id ?? "rooms"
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
    if (tab === "scripts") fetchScripts()
    if (tab === "templates") fetchTemplates()
    if (tab === "logs") { fetchLogs(); fetchRooms() }
  }, [tab, fetchRooms, fetchScripts, fetchTemplates, fetchLogs, fetchInstances])

  const showLogs = (roomId: string) => { logs.setRoomId(roomId); changeFilters({ tab: "logs" }) }

  return (
    <div>
      <PageHeader title="Warming System" icon={<Flame size={20} />} />
      <TabLinks current={tab} />

      {tab === "rooms" && <RoomsTab rooms={rooms} instances={instances} scripts={scripts.scripts} onShowLogs={showLogs} />}
      {tab === "scripts" && <ScriptsTab scripts={scripts} />}
      {tab === "templates" && <TemplatesTab templates={templates} />}
      {tab === "logs" && <LogsTab logs={logs} rooms={rooms.rooms} />}
    </div>
  )
}
