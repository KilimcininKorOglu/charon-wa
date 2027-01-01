import { FileText, Pause, Play, Plus, RefreshCw, RotateCcw, Save, Square, Trash2 } from "lucide-react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { Input } from "../../components/ui/Input"
import type { CreateWarmingRoomRequest, Instance, WarmingRoom, WarmingScript } from "../../lib/types"
import { RoomWizard } from "./RoomWizard"
import { CheckField, FieldLabel, ListNotice, ScriptSelect, SidePanel, TemperatureField } from "./shared"
import type { Rooms } from "./useRooms"

const statusVariant = (s: string) => {
  if (s === "ACTIVE") return "success" as const
  if (s === "PAUSED") return "warning" as const
  if (s === "FINISHED") return "info" as const
  return "muted" as const
}

interface RoomListProps {
  rooms: Rooms
  onShowLogs: (roomId: string) => void
}

function RoomCard({ room, rooms, onShowLogs }: RoomListProps & { room: WarmingRoom }) {
  const { selectedRoom, selectRoom, updateRoomStatus, restartRoom, deleteRoom } = rooms
  return (
    <div onClick={() => selectRoom(room)} className="cursor-pointer">
      <Card className={`flex items-center justify-between transition-colors ${selectedRoom?.id === room.id ? "border-cyber-green/30 bg-cyber-green/5" : "hover:bg-bg-hover"}`}>
        <div>
          <div className="flex items-center gap-2">
            <p className="text-sm font-bold text-cyber-green">{room.name}</p>
            <Badge variant={statusVariant(room.status)}>{room.status}</Badge>
            <Badge variant="muted">{room.roomType}</Badge>
          </div>
          <p className="text-xs text-cyber-green-muted mt-1">
            Sender: {room.senderInstanceId}{room.receiverInstanceId && ` → ${room.receiverInstanceId}`} | {room.intervalMinSeconds}-{room.intervalMaxSeconds}s | Seq: {room.currentSequence}
          </p>
        </div>
        <div className="flex items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
          {room.status !== "ACTIVE" && <Button variant="outline" size="sm" onClick={() => updateRoomStatus(room.id, "ACTIVE")}><Play size={13} /></Button>}
          {room.status === "ACTIVE" && <Button variant="outline" size="sm" onClick={() => updateRoomStatus(room.id, "PAUSED")}><Pause size={13} /></Button>}
          <Button variant="ghost" size="sm" onClick={() => updateRoomStatus(room.id, "STOPPED")}><Square size={13} /></Button>
          <Button variant="ghost" size="sm" onClick={() => restartRoom(room.id)}><RotateCcw size={13} /></Button>
          <Button variant="ghost" size="sm" onClick={() => onShowLogs(room.id)}><FileText size={13} /></Button>
          <Button variant="danger" size="sm" onClick={() => deleteRoom(room.id)}><Trash2 size={13} /></Button>
        </div>
      </Card>
    </div>
  )
}

function RoomList({ rooms, onShowLogs }: RoomListProps) {
  if (rooms.loading || rooms.error || rooms.rooms.length === 0) return <ListNotice loading={rooms.loading} error={rooms.error} onRetry={rooms.fetchRooms} text="No warming rooms yet." />
  return <div className="space-y-2">{rooms.rooms.map(room => <RoomCard key={room.id} room={room} rooms={rooms} onShowLogs={onShowLogs} />)}</div>
}

interface EditFieldsProps {
  form: CreateWarmingRoomRequest
  onChange: (patch: Partial<CreateWarmingRoomRequest>) => void
}

function EditAiFields({ form, onChange }: EditFieldsProps) {
  return (
    <div className="space-y-3 mt-3 pl-3 border-l-2 border-cyber-green/20">
      <div className="grid grid-cols-2 gap-2">
        <Input label="Provider" value={form.aiProvider || ""} onChange={(e) => onChange({ aiProvider: e.target.value })} />
        <Input label="Model" value={form.aiModel || ""} onChange={(e) => onChange({ aiModel: e.target.value })} />
      </div>
      <div>
        <FieldLabel>System Prompt</FieldLabel>
        <textarea value={form.aiSystemPrompt || ""} onChange={(e) => onChange({ aiSystemPrompt: e.target.value })}
          className="w-full bg-bg-input border border-border text-cyber-green px-2 py-1.5 text-xs font-mono focus:outline-none focus:border-cyber-green/50 h-16 resize-y" />
      </div>
      <div className="grid grid-cols-2 gap-2">
        <TemperatureField label="Temp" value={form.aiTemperature ?? 0.7} onChange={(aiTemperature) => onChange({ aiTemperature })} />
        <Input label="Tokens" type="number" value={form.aiMaxTokens ?? 150} onChange={(e) => onChange({ aiMaxTokens: parseInt(e.target.value) || 150 })} />
      </div>
      <CheckField checked={form.fallbackToScript ?? true} onChange={(checked) => onChange({ fallbackToScript: checked })}>
        Fallback to Script
      </CheckField>
    </div>
  )
}

function RoomEditor({ rooms, scripts }: { rooms: Rooms; scripts: WarmingScript[] }) {
  const { editRoom, changeEditRoom } = rooms
  return (
    <SidePanel title="Edit Room" onClose={rooms.closeRoom}>
      <div className="space-y-3 max-h-[70vh] overflow-y-auto pr-1">
        <Input label="Name" value={editRoom.name} onChange={(e) => changeEditRoom({ name: e.target.value })} />
        <ScriptSelect scripts={scripts} value={editRoom.scriptId} onChange={(scriptId) => changeEditRoom({ scriptId })} />
        <div className="grid grid-cols-2 gap-2">
          <Input label="Min (s)" type="number" value={editRoom.intervalMinSeconds} onChange={(e) => changeEditRoom({ intervalMinSeconds: parseInt(e.target.value) || 0 })} />
          <Input label="Max (s)" type="number" value={editRoom.intervalMaxSeconds} onChange={(e) => changeEditRoom({ intervalMaxSeconds: parseInt(e.target.value) || 0 })} />
        </div>
        <CheckField checked={editRoom.sendRealMessage} onChange={(checked) => changeEditRoom({ sendRealMessage: checked })}>
          Send Real Messages
        </CheckField>

        <div className="border-t border-border pt-3 mt-3">
          <CheckField checked={editRoom.aiEnabled || false} onChange={(checked) => changeEditRoom({ aiEnabled: checked })}>
            Enable AI Replies
          </CheckField>
          {editRoom.aiEnabled && <EditAiFields form={editRoom} onChange={changeEditRoom} />}
        </div>

        <Button onClick={rooms.saveRoom} loading={rooms.saving} disabled={!editRoom.name}>
          <Save size={12} className="mr-1" /> Save Changes
        </Button>
      </div>
    </SidePanel>
  )
}

export function RoomsTab({ rooms, instances, scripts, onShowLogs }: RoomListProps & { instances: Instance[]; scripts: WarmingScript[] }) {
  return (
    <div className="flex gap-4">
      <div className="flex-1 min-w-0">
        <div className="flex justify-end gap-2 mb-4">
          <Button variant="ghost" size="sm" onClick={rooms.fetchRooms}><RefreshCw size={14} className="mr-1.5" /> Refresh</Button>
          <Button size="sm" onClick={rooms.openWizard}><Plus size={14} className="mr-1.5" /> New Room</Button>
        </div>
        {rooms.showWizard && <RoomWizard rooms={rooms} instances={instances} scripts={scripts} />}
        <RoomList rooms={rooms} onShowLogs={onShowLogs} />
      </div>
      {rooms.selectedRoom && <RoomEditor key={rooms.selectedRoom.id} rooms={rooms} scripts={scripts} />}
    </div>
  )
}
