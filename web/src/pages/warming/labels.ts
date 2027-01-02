import type { WarmingLog, WarmingRoom } from "../../lib/types"

export const roomTypes: Record<WarmingRoom["roomType"], string> = {
  BOT_VS_BOT: "Bot with bot",
  HUMAN_VS_BOT: "Human with bot",
}

export const roomStatuses = {
  ACTIVE: { label: "Active", variant: "success" },
  PAUSED: { label: "Paused", variant: "warning" },
  STOPPED: { label: "Stopped", variant: "muted" },
  FINISHED: { label: "Finished", variant: "info" },
} as const

export const logStatuses = {
  SUCCESS: { label: "Sent", variant: "success" },
  FAILED: { label: "Failed", variant: "danger" },
} as const satisfies Record<WarmingLog["status"], unknown>
