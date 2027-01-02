import { useEffect, useState, useCallback } from "react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { CreatePanel } from "../../components/ui/CreatePanel"
import { MasterDetail } from "../../components/ui/DetailPanel"
import { IconButton } from "../../components/ui/IconButton"
import { Input } from "../../components/ui/Input"
import { ListNotice } from "../../components/ui/ListNotice"
import { PageHeader, SectionTitle } from "../../components/ui/PageHeader"
import { RefreshButton } from "../../components/ui/RefreshButton"
import { RowButton } from "../../components/ui/RowButton"
import { Plus, Trash2, QrCode, WifiOff, X } from "lucide-react"
import { QRCodeSVG } from "qrcode.react"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import { confirmAction } from "../../lib/confirm"
import { fetchAllInstances } from "../../lib/instances"
import { useTakenFocus } from "../../lib/useTakenFocus"
import { globalWs } from "../../lib/ws"
import { formatPhoneDisplay } from "../../lib/phone"
import type { ApiResponse, Instance, WsEvent } from "../../lib/types"
import toast from "react-hot-toast"
import { InstanceDetail, InstanceStatus } from "./InstanceDetail"
import { usePairing, type Pairing } from "./usePairing"

/** Holds the instances and follows their connection. */
function useInstanceList() {
  const [instances, setInstances] = useState<Instance[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")

  const fetchInstances = useCallback(async () => {
    try {
      setInstances(await fetchAllInstances())
      setError("")
    } catch (err) {
      setError(apiFailure(err, "Failed to load the instances").message)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    const load = async () => { await fetchInstances() }
    load()
    globalWs.connect()
    const handler = (event: WsEvent) => { if (event.event === "INSTANCE_STATUS_CHANGED") fetchInstances() }
    globalWs.on("*", handler)
    // The server does not repeat the events of a lost connection.
    const unsubscribe = globalWs.subscribe(() => { if (globalWs.isConnected()) fetchInstances() })
    return () => { globalWs.off("*", handler); unsubscribe() }
  }, [fetchInstances])

  const change = (instanceId: string, values: Partial<Instance>) =>
    setInstances((prev) => prev.map((inst) => inst.instanceId === instanceId ? { ...inst, ...values } : inst))

  return { instances, loading, error, fetchInstances, change }
}

function CreateForm({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const [circle, setCircle] = useState("")
  const [creating, setCreating] = useState(false)

  const create = async () => {
    setCreating(true)
    try {
      const res = await api.post<ApiResponse<{ instanceId: string }>>("/api/login", { circle: circle || "default" })
      if (res.data.success) {
        toast.success("Instance created")
        onCreated()
        onClose()
      } else { toast.error(res.data.message) }
    } catch (err) { toast.error(apiFailure(err, "Failed to create instance").message) } finally { setCreating(false) }
  }

  return (
    <CreatePanel title="Create Instance" onClose={onClose}>
      <div className="flex flex-wrap gap-3 items-end">
        <Input label="Circle" placeholder="default" value={circle} onChange={(e) => setCircle(e.target.value)} className="flex-1 basis-48" />
        <Button onClick={create} loading={creating}>Create</Button>
      </div>
    </CreatePanel>
  )
}

/** Comes above the list, so it scrolls into view: the row that started it can be far below. */
function PairingCard({ pairing }: { pairing: Pairing }) {
  const card = useTakenFocus<HTMLElement>()
  useEffect(() => { card.current?.scrollIntoView({ block: "nearest" }) }, [card])
  return (
    <section ref={card} tabIndex={-1} aria-label="Scan the QR code" className="scroll-mt-18 focus:outline-none"><Card className="mb-6 border-cyber-green/30">
      <div className="flex items-center justify-between gap-2 mb-3">
        <SectionTitle>Scan the QR code</SectionTitle>
        <IconButton onClick={pairing.cancel} title="Cancel the pairing"><X size={16} /></IconButton>
      </div>
      <p className="text-xs text-cyber-green-muted break-all">{pairing.scanningId}</p>
      <div className="flex justify-center p-4">
        <div className="bg-white p-3 rounded">
          {/* The code is a pairing secret, so it is drawn here and sent nowhere. */}
          <QRCodeSVG value={pairing.qr} size={200} title="QR Code" />
        </div>
      </div>
      <p className="text-xs text-cyber-green-muted text-center mt-2">In WhatsApp open Linked Devices, then scan this code.</p>
    </Card></section>
  )
}

interface InstanceRowProps {
  instance: Instance
  selected: boolean
  pairing: Pairing
  onSelect: () => void
  onLogout: () => void
  onDelete: () => void
}

function InstanceRow({ instance, selected, pairing, onSelect, onLogout, onDelete }: InstanceRowProps) {
  return (
    <div onClick={onSelect} className="cursor-pointer">
      <Card className={`flex flex-wrap items-center justify-between gap-3 transition-colors ${selected ? "border-cyber-green/30 bg-cyber-green/5" : "hover:bg-bg-hover"}`}>
        <div className="min-w-0 flex-1 basis-56">
          <RowButton expanded={selected} className="text-sm break-all">{instance.instanceId}</RowButton>
          <div className="flex flex-wrap items-center gap-2 mt-1">
            <InstanceStatus instance={instance} />
            {instance.circle && <Badge variant="muted">{instance.circle}</Badge>}
            {instance.webhookUrl && <Badge variant="info">Webhook</Badge>}
            {instance.phoneNumber && <span className="text-xs text-cyber-green-muted whitespace-nowrap" title={instance.phoneNumber}>{formatPhoneDisplay(instance.phoneNumber)}</span>}
          </div>
        </div>
        <div className="flex items-center gap-1.5 shrink-0" onClick={(e) => e.stopPropagation()}>
          {instance.isConnected
            ? <Button variant="ghost" size="sm" onClick={onLogout} title="Log out"><WifiOff size={14} /></Button>
            : <Button variant="outline" size="sm" onClick={() => pairing.start(instance.instanceId)} aria-disabled={pairing.scanningId === instance.instanceId} className="aria-disabled:opacity-40"><QrCode size={14} className="mr-1" /> QR</Button>}
          <Button variant="danger" size="sm" onClick={onDelete} title="Delete"><Trash2 size={14} /></Button>
        </div>
      </Card>
    </div>
  )
}

export function InstancesPage() {
  const { instances, loading, error, fetchInstances, change } = useInstanceList()
  const pairing = usePairing()
  const [showCreate, setShowCreate] = useState(false)
  const [selectedId, setSelectedId] = useState("")
  const selected = instances.find((inst) => inst.instanceId === selectedId)

  const handleDelete = async (instanceId: string) => {
    if (!await confirmAction({ title: `Delete the instance ${instanceId}?`, action: "Delete the instance" })) return
    try {
      await api.delete(`/api/instances/${instanceId}`)
      toast.success("Instance deleted")
      fetchInstances()
    } catch (err) { toast.error(apiFailure(err, "Failed to delete instance").message) }
  }

  const handleLogout = async (instanceId: string) => {
    try {
      const res = await api.post<ApiResponse<{ confirmed: boolean }>>(`/api/logout/${instanceId}`)
      if (res.data.data?.confirmed === false) toast.error(res.data.message, { duration: 10000 })
      else toast.success("Instance disconnected")
      fetchInstances()
    } catch (err) { toast.error(apiFailure(err, "Failed to disconnect").message) }
  }

  return (
    <MasterDetail panel={selected && <InstanceDetail key={selectedId} instance={selected} onChange={change} onClose={() => setSelectedId("")} />}>
      <PageHeader title="Instances">
        <RefreshButton onRefresh={fetchInstances} />
        <Button onClick={() => setShowCreate(true)} size="sm"><Plus size={14} className="mr-1.5" /> New Instance</Button>
      </PageHeader>

      {showCreate && <CreateForm onClose={() => setShowCreate(false)} onCreated={fetchInstances} />}
      {pairing.qr && <PairingCard pairing={pairing} />}

      {loading || error || instances.length === 0 ? (
        <ListNotice loading={loading} error={error} onRetry={fetchInstances} text="No instances yet. Create one to get started." />
      ) : (
        <div className="space-y-2">
          {instances.map((inst) => (
            <InstanceRow key={inst.instanceId} instance={inst} selected={selectedId === inst.instanceId} pairing={pairing}
              onSelect={() => setSelectedId(inst.instanceId)} onLogout={() => handleLogout(inst.instanceId)} onDelete={() => handleDelete(inst.instanceId)} />
          ))}
        </div>
      )}
    </MasterDetail>
  )
}
