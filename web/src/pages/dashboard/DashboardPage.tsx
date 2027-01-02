import { useEffect, useState, useSyncExternalStore } from "react"
import { Card } from "../../components/ui/Card"
import { LoadError } from "../../components/ui/LoadError"
import { Badge } from "../../components/ui/Badge"
import { PageHeader, SectionTitle } from "../../components/ui/PageHeader"
import {
  Smartphone,
  Wifi,
  Users,
  Flame,
  Rocket,
  Activity,
} from "lucide-react"
import { globalWs } from "../../lib/ws"
import { useAnswer } from "../../lib/useAnswer"
import { useAuthStore } from "../../stores/authStore"
import type { AdminStats, WsEvent } from "../../lib/types"

const gridClass = "grid grid-cols-1 min-[400px]:grid-cols-2 md:grid-cols-3 gap-4"

interface StatCardProps {
  icon: React.ElementType
  label: string
  value: number | string
  glow?: boolean
}

function StatCard({ icon: Icon, label, value, glow }: StatCardProps) {
  return (
    <Card glow={glow} className="flex items-center gap-3">
      <div className="p-3 bg-cyber-green/5 border border-cyber-green/10 rounded">
        <Icon size={20} className="text-cyber-green" />
      </div>
      <div className="min-w-0">
        <p className="text-xs text-cyber-green-muted">{label}</p>
        <p className="text-2xl font-bold text-cyber-green mt-0.5 tabular-nums">{value}</p>
      </div>
    </Card>
  )
}

/** The numbers of the whole server, which only an admin may read. */
function Stats() {
  const { data: stats, error, reload } = useAnswer<AdminStats>("/api/admin/stats", "Failed to load the stats")

  if (error) return <Card><LoadError message={error} onRetry={reload} /></Card>
  if (!stats) {
    return (
      <div className={gridClass}>
        {[...Array(6)].map((_, i) => (
          <Card key={i} className="animate-pulse">
            <div className="h-12 bg-bg-hover rounded" />
          </Card>
        ))}
      </div>
    )
  }
  return (
    <div className={gridClass}>
      <StatCard icon={Users} label="Total Users" value={stats.totalUsers} />
      <StatCard icon={Activity} label="Active Users" value={stats.activeUsers} />
      <StatCard icon={Smartphone} label="Total Instances" value={stats.totalInstances} glow />
      <StatCard icon={Wifi} label="Connected" value={stats.connectedInstances} glow />
      <StatCard icon={Flame} label="Active Warming" value={stats.activeWarmingRooms} />
      <StatCard icon={Rocket} label="Active Workers" value={stats.activeWorkers} />
    </div>
  )
}

function eventVariant(name: string) {
  if (name.includes("ERROR") || name.includes("FAILED")) return "danger"
  if (name.includes("CONNECTED") || name.includes("SUCCESS")) return "success"
  return "info"
}

function EventRow({ event }: { event: WsEvent }) {
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs py-1.5 border-b border-border last:border-0">
      <span className="text-cyber-green-muted w-20 shrink-0">{new Date(event.timestamp).toLocaleTimeString()}</span>
      <Badge variant={eventVariant(event.event)}>{event.event}</Badge>
      <span className="text-cyber-green-muted truncate min-w-0">
        {typeof event.data === "object" ? JSON.stringify(event.data) : String(event.data)}
      </span>
    </div>
  )
}

export function DashboardPage() {
  const isAdmin = useAuthStore((state) => state.user?.role === "admin")
  const [events, setEvents] = useState<WsEvent[]>([])
  const connected = useSyncExternalStore(globalWs.subscribe, globalWs.isConnected)

  // WebSocket events
  useEffect(() => {
    globalWs.connect()

    const handler = (event: WsEvent) => {
      setEvents((prev) => [event, ...prev].slice(0, 50))
    }

    globalWs.on("*", handler)
    return () => {
      globalWs.off("*", handler)
    }
  }, [])

  return (
    <div>
      <PageHeader title="Dashboard">
        <Badge variant={connected ? "success" : "danger"}>{connected ? "Live" : "Disconnected"}</Badge>
      </PageHeader>

      {isAdmin ? <Stats /> : (
        <Card>
          <p className="text-cyber-green-muted text-sm">
            Stats are available for admin users only.
          </p>
        </Card>
      )}

      <div className="mt-8 space-y-3">
        <SectionTitle>Live Events</SectionTitle>
        <Card className="max-h-80 overflow-y-auto">
          {events.length === 0 ? (
            <p className="text-cyber-green-muted text-xs">
              {connected ? "No events yet. New ones appear here." : "No connection to the server. Events appear here when it is back."}
            </p>
          ) : (
            events.map((event, i) => <EventRow key={i} event={event} />)
          )}
        </Card>
      </div>
    </div>
  )
}
