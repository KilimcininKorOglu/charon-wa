import { useCallback, useState } from "react"
import toast from "react-hot-toast"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import { confirmAction } from "../../lib/confirm"
import { fetchAllPages } from "../../lib/pages"
import type { ApiResponse, CreateWarmingRoomRequest, WarmingRoom } from "../../lib/types"
import { defaultRoom, roomToForm } from "./forms"

/** Holds the rooms, the wizard for a new room and the edit form. */
export function useRooms() {
  const [rooms, setRooms] = useState<WarmingRoom[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState("")
  const [showWizard, setShowWizard] = useState(false)
  const [wizardStep, setWizardStep] = useState(1)
  const [roomForm, setRoomForm] = useState<CreateWarmingRoomRequest>({ ...defaultRoom })
  const [creating, setCreating] = useState(false)
  const [selectedRoom, setSelectedRoom] = useState<WarmingRoom | null>(null)
  const [editRoom, setEditRoom] = useState<CreateWarmingRoomRequest>({ ...defaultRoom })
  const [saving, setSaving] = useState(false)

  const fetchRooms = useCallback(async () => {
    setLoading(true)
    try {
      setRooms(await fetchAllPages<WarmingRoom>("/api/warming/rooms", "rooms"))
      setError("")
    } catch (err) { setError(apiFailure(err, "Failed to load the rooms").message) } finally { setLoading(false) }
  }, [])

  const openWizard = () => { setShowWizard(true); setWizardStep(1); setRoomForm({ ...defaultRoom }) }

  const createRoom = async () => {
    setCreating(true)
    try {
      const res = await api.post<ApiResponse>("/api/warming/rooms", roomForm)
      if (res.data.success) {
        toast.success("Room created")
        setShowWizard(false)
        setRoomForm({ ...defaultRoom })
        setWizardStep(1)
        fetchRooms()
      } else { toast.error(res.data.message) }
    } catch (err) { toast.error(apiFailure(err, "Failed to create room").message) } finally { setCreating(false) }
  }

  const updateRoomStatus = async (id: string, status: string) => {
    try { await api.patch(`/api/warming/rooms/${id}/status`, { status }); toast.success(`Room ${status.toLowerCase()}`); fetchRooms() }
    catch (err) { toast.error(apiFailure(err, "Failed to change the room status").message) }
  }
  const restartRoom = async (id: string) => {
    try { await api.post(`/api/warming/rooms/${id}/restart`); toast.success("Restarted"); fetchRooms() }
    catch (err) { toast.error(apiFailure(err, "Failed to restart the room").message) }
  }
  const deleteRoom = async ({ id, name }: WarmingRoom) => {
    if (!await confirmAction({ title: `Delete the room ${name}?`, action: "Delete the room" })) return
    try { await api.delete(`/api/warming/rooms/${id}`); toast.success("Deleted"); if (selectedRoom?.id === id) setSelectedRoom(null); fetchRooms() }
    catch (err) { toast.error(apiFailure(err, "Failed to delete the room").message) }
  }

  const selectRoom = (room: WarmingRoom) => {
    setSelectedRoom(room)
    setEditRoom(roomToForm(room))
  }
  const saveRoom = async () => {
    if (!selectedRoom) return
    setSaving(true)
    try {
      await api.put(`/api/warming/rooms/${selectedRoom.id}`, editRoom)
      toast.success("Room updated"); fetchRooms()
    } catch (err) { toast.error(apiFailure(err, "Failed to update the room").message) } finally { setSaving(false) }
  }

  return {
    rooms, loading, error, fetchRooms,
    showWizard, openWizard, closeWizard: () => setShowWizard(false), wizardStep, setWizardStep,
    roomForm, changeRoomForm: (patch: Partial<CreateWarmingRoomRequest>) => setRoomForm({ ...roomForm, ...patch }),
    creating, createRoom,
    updateRoomStatus, restartRoom, deleteRoom,
    selectedRoom, selectRoom, closeRoom: () => setSelectedRoom(null),
    editRoom, changeEditRoom: (patch: Partial<CreateWarmingRoomRequest>) => setEditRoom({ ...editRoom, ...patch }),
    saving, saveRoom,
  }
}

export type Rooms = ReturnType<typeof useRooms>
