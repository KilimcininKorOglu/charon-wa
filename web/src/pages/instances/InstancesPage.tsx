import { useEffect, useState, useCallback } from "react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { Input } from "../../components/ui/Input"
import {
  Plus,
  Trash2,
  QrCode,
  WifiOff,
  RefreshCw,
  X,
  Save,
  Smartphone,
} from "lucide-react"
import { QRCodeSVG } from "qrcode.react"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import { fetchAllInstances } from "../../lib/instances"
import { globalWs } from "../../lib/ws"
import { formatPhoneDisplay } from "../../lib/phone"
import type { ApiResponse, Instance, DeviceInfo, WsEvent } from "../../lib/types"
import toast from "react-hot-toast"
import { WebhookForm } from "./WebhookForm"

/** The events after which the API sends no further QR code. */
const PAIRING_END_EVENTS = new Set(["QR_SUCCESS", "QR_TIMEOUT", "QR_CANCELLED", "INSTANCE_ERROR"])

/** WhatsApp accepts a code for at most 60 seconds. The rest is time for the next one to arrive. */
const QR_LIFETIME_MS = 65_000

export function InstancesPage() {
  const [instances, setInstances] = useState<Instance[]>([])
  const [loading, setLoading] = useState(true)
  const [creating, setCreating] = useState(false)
  const [circle, setCircle] = useState("")
  const [showCreate, setShowCreate] = useState(false)
  const [qrData, setQrData] = useState<{ instanceId: string; qr: string } | null>(null)
  const [scanningId, setScanningId] = useState<string | null>(null)

  // Detail panel
  const [selected, setSelected] = useState<Instance | null>(null)
  const [deviceInfo, setDeviceInfo] = useState<DeviceInfo | null>(null)
  const [editForm, setEditForm] = useState({ circle: "", description: "", used: false })
  const [saving, setSaving] = useState(false)
  const [refreshingStatus, setRefreshingStatus] = useState(false)

  const fetchInstances = useCallback(async () => {
    try {
      setInstances(await fetchAllInstances())
    } catch {
      toast.error("Failed to fetch instances")
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => { fetchInstances() }, [fetchInstances])

  // WebSocket
  useEffect(() => {
    globalWs.connect()
    const handler = (event: WsEvent) => {
      const data = event.data as Record<string, string>
      if (event.event === "INSTANCE_STATUS_CHANGED") fetchInstances()
      if (!scanningId || data.instance_id !== scanningId) return

      if (event.event === "QR_GENERATED") {
        setQrData({ instanceId: scanningId, qr: data.qr_data })
      } else if (PAIRING_END_EVENTS.has(event.event)) {
        setQrData(null)
        setScanningId(null)
        if (event.event === "QR_SUCCESS") toast.success(`Instance ${scanningId} connected`)
        if (event.event === "QR_TIMEOUT") toast.error("The QR code expired. Create a new one.")
        if (event.event === "INSTANCE_ERROR") toast.error(`Pairing failed: ${data.error}`)
      }
    }
    globalWs.on("*", handler)
    return () => globalWs.off("*", handler)
  }, [scanningId, fetchInstances])

  // The server does not repeat the events of a lost connection.
  useEffect(() => globalWs.subscribe(() => { if (globalWs.isConnected()) fetchInstances() }), [fetchInstances])

  // A running pairing renews its code in time. Without a new one it has ended, and the
  // event that says so was lost.
  useEffect(() => {
    if (!scanningId) return
    const timer = setTimeout(() => {
      setQrData(null)
      setScanningId(null)
      toast.error("The QR code expired. Create a new one.")
    }, QR_LIFETIME_MS)
    return () => clearTimeout(timer)
  }, [scanningId, qrData])

  const handleSelectInstance = async (inst: Instance) => {
    setSelected(inst)
    setEditForm({ circle: inst.circle || "", description: inst.description || "", used: inst.used })
    setDeviceInfo(null)
    if (inst.isConnected) {
      try {
        const res = await api.get<ApiResponse<DeviceInfo>>(`/api/info-device/${inst.instanceId}`)
        if (res.data.success && res.data.data) setDeviceInfo(res.data.data)
      } catch { /* ignore */ }
    }
  }

  const handleCreate = async () => {
    setCreating(true)
    try {
      const res = await api.post<ApiResponse<{ instanceId: string }>>("/api/login", { circle: circle || "default" })
      if (res.data.success) {
        toast.success("Instance created")
        setShowCreate(false)
        setCircle("")
        fetchInstances()
      } else { toast.error(res.data.message) }
    } catch (err) { toast.error(apiFailure(err, "Failed to create instance").message) } finally { setCreating(false) }
  }

  const handleScanQR = async (instanceId: string) => {
    setScanningId(instanceId)
    setQrData(null)
    try { await api.get(`/api/qr/${instanceId}`) } catch (err) { toast.error(apiFailure(err, "Failed to start QR scan").message); setScanningId(null) }
  }

  const handleDelete = async (instanceId: string) => {
    if (!confirm(`Delete instance ${instanceId}?`)) return
    try {
      await api.delete(`/api/instances/${instanceId}`)
      toast.success("Instance deleted")
      if (selected?.instanceId === instanceId) setSelected(null)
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

  const handleSaveEdit = async () => {
    if (!selected) return
    setSaving(true)
    try {
      await api.patch(`/api/instances/${selected.instanceId}`, editForm)
      toast.success("Instance updated")
      fetchInstances()
    } catch (err) { toast.error(apiFailure(err, "Failed to update").message) } finally { setSaving(false) }
  }

  const handleWebhookChange = (instanceId: string, webhookUrl: string) => {
    const update = (inst: Instance) => inst.instanceId === instanceId ? { ...inst, webhookUrl } : inst
    setInstances((prev) => prev.map(update))
    setSelected((prev) => prev && update(prev))
  }

  const refreshStatus = async () => {
    if (!selected) return
    setRefreshingStatus(true)
    try {
      const res = await api.get<ApiResponse<{ instanceId: string; isConnected: boolean; jid: string }>>(`/api/status/${selected.instanceId}`)
      if (res.data.success && res.data.data) {
        const { isConnected } = res.data.data
        setSelected({ ...selected, isConnected })
        setInstances((prev) => prev.map((i) => i.instanceId === selected.instanceId ? { ...i, isConnected } : i))
        toast.success(isConnected ? "Connected" : "Disconnected")
      }
    } catch (err) { toast.error(apiFailure(err, "Failed to check status").message) } finally { setRefreshingStatus(false) }
  }

  const statusBadge = (inst: Instance) => {
    if (inst.isConnected) return <Badge variant="success">Connected</Badge>
    if (inst.status === "logged_out") return <Badge variant="danger">Logged Out</Badge>
    return <Badge variant="warning">Disconnected</Badge>
  }

  return (
    <div className="flex gap-4">
      {/* Left: Instance List */}
      <div className="flex-1 min-w-0">
        <div className="flex items-center justify-between mb-6">
          <h2 className="text-xl font-bold text-cyber-green">Instances</h2>
          <div className="flex gap-2">
            <Button variant="ghost" onClick={fetchInstances} size="sm">
              <RefreshCw size={14} className="mr-1.5" /> Refresh
            </Button>
            <Button onClick={() => setShowCreate(true)} size="sm">
              <Plus size={14} className="mr-1.5" /> New Instance
            </Button>
          </div>
        </div>

        {showCreate && (
          <Card className="mb-6 border-cyber-green/20">
            <div className="flex items-center justify-between mb-3">
              <h3 className="text-sm font-bold text-cyber-green-dim uppercase">Create Instance</h3>
              <button onClick={() => setShowCreate(false)} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer" title="Close"><X size={16} /></button>
            </div>
            <div className="flex gap-3">
              <Input placeholder="Circle (e.g. default)" value={circle} onChange={(e) => setCircle(e.target.value)} className="flex-1" />
              <Button onClick={handleCreate} loading={creating}>Create</Button>
            </div>
          </Card>
        )}

        {qrData && (
          <Card className="mb-6 border-cyber-green/30 shadow-[0_0_20px_rgba(0,255,65,0.1)]">
            <div className="flex items-center justify-between mb-3">
              <h3 className="text-sm font-bold text-cyber-green uppercase">Scan QR — {qrData.instanceId}</h3>
              <button onClick={() => { api.delete(`/api/qr-cancel/${qrData.instanceId}`).catch(() => {}); setQrData(null); setScanningId(null) }} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer" title="Close"><X size={16} /></button>
            </div>
            <div className="flex justify-center p-4">
              <div className="bg-white p-3 rounded">
                {/* The code is a pairing secret, so it is drawn here and sent nowhere. */}
                <QRCodeSVG value={qrData.qr} size={200} title="QR Code" />
              </div>
            </div>
            <p className="text-xs text-cyber-green-muted text-center mt-2">Open WhatsApp → Linked Devices → Scan this QR code</p>
          </Card>
        )}

        {loading ? (
          <div className="space-y-3">
            {[...Array(3)].map((_, i) => <Card key={i} className="animate-pulse"><div className="h-12 bg-bg-hover rounded" /></Card>)}
          </div>
        ) : instances.length === 0 ? (
          <Card><p className="text-cyber-green-muted text-sm text-center py-8">No instances yet. Create one to get started.</p></Card>
        ) : (
          <div className="space-y-2">
            {instances.map((inst) => (
              <Card
                key={inst.instanceId}
                className={`flex items-center justify-between cursor-pointer transition-colors ${selected?.instanceId === inst.instanceId ? "border-cyber-green/30 bg-cyber-green/5" : "hover:bg-bg-hover"}`}
              >
                <div className="flex items-center gap-4 flex-1 min-w-0" onClick={() => handleSelectInstance(inst)}>
                  <div className={`w-2 h-2 rounded-full shrink-0 ${inst.isConnected ? "bg-cyber-green shadow-[0_0_8px_rgba(0,255,65,0.5)]" : "bg-cyber-green-muted"}`} />
                  <div className="min-w-0">
                    <p className="text-sm font-mono text-cyber-green truncate">{inst.instanceId}</p>
                    <div className="flex items-center gap-2 mt-0.5">
                      {statusBadge(inst)}
                      {inst.circle && <Badge variant="muted">{inst.circle}</Badge>}
                      {inst.webhookUrl && <Badge variant="info">Webhook</Badge>}
                      {inst.phoneNumber && <span className="text-xs text-cyber-green-muted" title={inst.phoneNumber}>{formatPhoneDisplay(inst.phoneNumber)}</span>}
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  {!inst.isConnected && (
                    <Button variant="outline" size="sm" onClick={(e) => { e.stopPropagation(); handleScanQR(inst.instanceId) }} disabled={scanningId === inst.instanceId}>
                      <QrCode size={13} className="mr-1" /> QR
                    </Button>
                  )}
                  {inst.isConnected && (
                    <Button variant="ghost" size="sm" onClick={(e) => { e.stopPropagation(); handleLogout(inst.instanceId) }} title="Log out">
                      <WifiOff size={13} />
                    </Button>
                  )}
                  <Button variant="danger" size="sm" onClick={(e) => { e.stopPropagation(); handleDelete(inst.instanceId) }} title="Delete">
                    <Trash2 size={13} />
                  </Button>
                </div>
              </Card>
            ))}
          </div>
        )}
      </div>

      {/* Right: Detail Panel */}
      {selected && (
        <div className="w-80 shrink-0">
          <Card>
            <div className="flex items-center justify-between mb-4">
              <h3 className="text-sm font-bold text-cyber-green-dim uppercase">Instance Detail</h3>
              <button onClick={() => setSelected(null)} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer" title="Close"><X size={14} /></button>
            </div>

            {/* ID & Status */}
            <div className="space-y-2 text-xs mb-4 pb-4 border-b border-border">
              <div>
                <span className="text-cyber-green-muted">ID: </span>
                <span className="text-cyber-green font-mono">{selected.instanceId}</span>
              </div>
              <div className="flex items-center gap-2">
                <span className="text-cyber-green-muted">Status: </span>
                {statusBadge(selected)}
                <button onClick={refreshStatus} disabled={refreshingStatus}
                  className="text-cyber-green-muted hover:text-cyber-green cursor-pointer ml-auto disabled:opacity-50" title="Refresh status">
                  <RefreshCw size={11} className={refreshingStatus ? "animate-spin" : ""} />
                </button>
              </div>
              {selected.phoneNumber && (
                <div>
                  <span className="text-cyber-green-muted">Phone: </span>
                  <span className="text-cyber-green" title={selected.phoneNumber}>{formatPhoneDisplay(selected.phoneNumber)}</span>
                </div>
              )}
            </div>

            {/* Device Info */}
            {deviceInfo && (
              <div className="space-y-2 text-xs mb-4 pb-4 border-b border-border">
                <div className="flex items-center gap-1.5 mb-2">
                  <Smartphone size={12} className="text-cyber-green-dim" />
                  <span className="text-cyber-green-dim font-bold uppercase tracking-wider">Device Info</span>
                </div>
                <div>
                  <span className="text-cyber-green-muted">JID: </span>
                  <span className="text-cyber-green font-mono text-[10px]">{deviceInfo.jid}</span>
                </div>
                <div>
                  <span className="text-cyber-green-muted">Phone: </span>
                  <span className="text-cyber-green" title={deviceInfo.phoneNumber}>{formatPhoneDisplay(deviceInfo.phoneNumber)}</span>
                </div>
              </div>
            )}

            {/* Edit Form */}
            <div className="space-y-3 mb-4 pb-4 border-b border-border">
              <h4 className="text-xs font-bold text-cyber-green-dim uppercase tracking-wider">Edit</h4>
              <Input label="Circle" value={editForm.circle} onChange={(e) => setEditForm({ ...editForm, circle: e.target.value })} />
              <Input label="Description" value={editForm.description} onChange={(e) => setEditForm({ ...editForm, description: e.target.value })} />
              <label className="flex items-center gap-2 text-xs text-cyber-green cursor-pointer">
                <input type="checkbox" checked={editForm.used} onChange={(e) => setEditForm({ ...editForm, used: e.target.checked })} className="accent-cyber-green" />
                Mark as used
              </label>
              <Button size="sm" onClick={handleSaveEdit} loading={saving}>
                <Save size={12} className="mr-1" /> Save
              </Button>
            </div>

            <WebhookForm key={selected.instanceId} instance={selected} onChange={handleWebhookChange} />
          </Card>
        </div>
      )}
    </div>
  )
}
