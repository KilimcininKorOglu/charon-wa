import { storedPhoneToInput } from "../../lib/phone"
import type { CreateWarmingRoomRequest, WarmingRoom } from "../../lib/types"

export const selectClass = "w-full bg-bg-input border border-border text-cyber-green px-3 py-2 text-xs font-mono focus:outline-none focus:border-cyber-green/50 appearance-none cursor-pointer"

export const defaultRoom: CreateWarmingRoomRequest = {
  name: "", senderInstanceId: "", receiverInstanceId: "", scriptId: 0,
  intervalMinSeconds: 60, intervalMaxSeconds: 120, sendRealMessage: false,
  roomType: "BOT_VS_BOT", whitelistedNumber: "", replyDelayMin: 10,
  replyDelayMax: 60, aiEnabled: false, aiProvider: "gemini",
  aiModel: "gemini-flash-latest", aiSystemPrompt: "", aiTemperature: 0.7,
  aiMaxTokens: 150, fallbackToScript: true,
}

// A template is a list of lines. The example shows the required fields.
export const defaultTemplate = {
  name: "", category: "casual",
  structure: JSON.stringify([{ actorRole: "ACTOR_A", messageType: "GREETING", messageOptions: ["Hello"] }], null, 2),
}

function aiFields(room: WarmingRoom) {
  return {
    aiEnabled: room.aiEnabled || false,
    aiProvider: room.aiProvider || "gemini",
    aiModel: room.aiModel || "gemini-flash-latest",
    aiSystemPrompt: room.aiSystemPrompt || "",
    aiTemperature: room.aiTemperature ?? 0.7,
    aiMaxTokens: room.aiMaxTokens ?? 150,
    fallbackToScript: room.fallbackToScript ?? true,
  }
}

/** The values of the edit form for a stored room, with the default for each missing field. */
export function roomToForm(room: WarmingRoom): CreateWarmingRoomRequest {
  return {
    name: room.name, senderInstanceId: room.senderInstanceId,
    receiverInstanceId: room.receiverInstanceId || "",
    scriptId: room.scriptId, intervalMinSeconds: room.intervalMinSeconds,
    intervalMaxSeconds: room.intervalMaxSeconds,
    sendRealMessage: room.sendRealMessage || false,
    roomType: room.roomType,
    whitelistedNumber: storedPhoneToInput(room.whitelistedNumber || ""),
    replyDelayMin: room.replyDelayMin || 10,
    replyDelayMax: room.replyDelayMax || 60,
    ...aiFields(room),
  }
}
