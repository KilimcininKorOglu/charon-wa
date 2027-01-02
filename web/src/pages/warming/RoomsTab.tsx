import { FileText, Pause, Play, Plus, RotateCcw, Save, Square, Trash2 } from "lucide-react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { CheckField } from "../../components/ui/CheckField"
import { DetailPanel, MasterDetail } from "../../components/ui/DetailPanel"
import { Input } from "../../components/ui/Input"
import { ListNotice } from "../../components/ui/ListNotice"
import { RefreshButton } from "../../components/ui/RefreshButton"
import { RowButton } from "../../components/ui/RowButton"
import type { Instance, WarmingRoom, WarmingScript } from "../../lib/types"
import { AiFields } from "./AiFields"
import { roomStatuses, roomTypes } from "./labels"
import { RoomWizard } from "./RoomWizard"
import { ScriptSelect } from "./shared"
import type { Rooms } from "./useRooms"

interface RoomListProps {
  rooms: Rooms
  onShowLogs: (roomId: string) => void
}

function RoomActions({ room, rooms, onShowLogs }: RoomListProps & { room: WarmingRoom }) {
  const { updateRoomStatus, restartRoom, deleteRoom } = rooms
  return (
    <div className="flex flex-wrap items-center gap-1.5" onClick={(e) => e.stopPropagation()}>
      {room.status === "ACTIVE"
        ? <Button variant="outline" size="sm" onClick={() => updateRoomStatus(room.id, "PAUSED")} title="Pause"><Pause size={14} /></Button>
        : <Button variant="outline" size="sm" onClick={() => updateRoomStatus(room.id, "ACTIVE")} title="Start"><Play size={14} /></Button>}
      <Button variant="ghost" size="sm" onClick={() => updateRoomStatus(room.id, "STOPPED")} title="Stop"><Square size={14} /></Button>
      <Button variant="ghost" size="sm" onClick={() => restartRoom(room.id)} title="Restart"><RotateCcw size={14} /></Button>
      <Button variant="ghost" size="sm" onClick={() => onShowLogs(room.id)} title="Show the logs"><FileText size={14} /></Button>
      <Button variant="danger" size="sm" onClick={() => deleteRoom(room.id)} title="Delete"><Trash2 size={14} /></Button>
    </div>
  )
}

function RoomCard({ room, rooms, onShowLogs }: RoomListProps & { room: WarmingRoom }) {
  const selected = rooms.selectedRoom?.id === room.id
  const status = roomStatuses[room.status]
  return (
    <div onClick={() => rooms.selectRoom(room)} className="cursor-pointer">
      <Card className={`flex flex-wrap items-center justify-between gap-3 transition-colors ${selected ? "border-cyber-green/30 bg-cyber-green/5" : "hover:bg-bg-hover"}`}>
        <div className="min-w-0 flex-1 basis-64">
          <div className="flex flex-wrap items-center gap-2">
            <RowButton expanded={selected} className="text-sm font-bold break-words">{room.name}</RowButton>
            <Badge variant={status.variant}>{status.label}</Badge>
            <Badge variant="muted">{roomTypes[room.roomType]}</Badge>
          </div>
          <p className="flex flex-wrap gap-x-4 text-xs text-cyber-green-muted mt-1">
            <span className="break-all">Sender: {room.senderInstanceId}</span>
            {room.receiverInstanceId && <span className="break-all">Receiver: {room.receiverInstanceId}</span>}
            <span>Interval: {room.intervalMinSeconds}-{room.intervalMaxSeconds}s</span>
            <span>Line: {room.currentSequence}</span>
          </p>
        </div>
        <RoomActions room={room} rooms={rooms} onShowLogs={onShowLogs} />
      </Card>
    </div>
  )
}

function RoomList({ rooms, onShowLogs }: RoomListProps) {
  if (rooms.loading || rooms.error || rooms.rooms.length === 0) return <ListNotice loading={rooms.loading} error={rooms.error} onRetry={rooms.fetchRooms} text="No warming rooms yet." />
  return <div className="space-y-2">{rooms.rooms.map(room => <RoomCard key={room.id} room={room} rooms={rooms} onShowLogs={onShowLogs} />)}</div>
}

function RoomEditor({ rooms, scripts }: { rooms: Rooms; scripts: WarmingScript[] }) {
  const { editRoom, changeEditRoom } = rooms
  return (
    <DetailPanel title="Edit Room" onClose={rooms.closeRoom}>
      <div className="space-y-3">
        <Input label="Name" value={editRoom.name} onChange={(e) => changeEditRoom({ name: e.target.value })} />
        <ScriptSelect scripts={scripts} value={editRoom.scriptId} onChange={(scriptId) => changeEditRoom({ scriptId })} />
        <div className="grid grid-cols-2 gap-3">
          <Input label="Interval Min (s)" type="number" value={editRoom.intervalMinSeconds} onChange={(e) => changeEditRoom({ intervalMinSeconds: parseInt(e.target.value) || 0 })} />
          <Input label="Interval Max (s)" type="number" value={editRoom.intervalMaxSeconds} onChange={(e) => changeEditRoom({ intervalMaxSeconds: parseInt(e.target.value) || 0 })} />
        </div>
        <CheckField checked={editRoom.sendRealMessage} onChange={(sendRealMessage) => changeEditRoom({ sendRealMessage })}>Send Real Messages</CheckField>
        <div className="space-y-3 border-t border-border pt-3">
          <AiFields form={editRoom} onChange={changeEditRoom} />
        </div>
        <Button onClick={rooms.saveRoom} loading={rooms.saving} disabled={!editRoom.name}>
          <Save size={12} className="mr-1" /> Save Changes
        </Button>
      </div>
    </DetailPanel>
  )
}

export function RoomsTab({ rooms, instances, scripts, onShowLogs }: RoomListProps & { instances: Instance[]; scripts: WarmingScript[] }) {
  return (
    <MasterDetail panel={rooms.selectedRoom && <RoomEditor key={rooms.selectedRoom.id} rooms={rooms} scripts={scripts} />}>
      <div className="flex justify-end gap-2 mb-4">
        <RefreshButton onRefresh={rooms.fetchRooms} />
        <Button size="sm" onClick={rooms.openWizard}><Plus size={14} className="mr-1.5" /> New Room</Button>
      </div>
      {rooms.showWizard && <RoomWizard rooms={rooms} instances={instances} scripts={scripts} />}
      <RoomList rooms={rooms} onShowLogs={onShowLogs} />
    </MasterDetail>
  )
}
