import { CheckField } from "../../components/ui/CheckField"
import { Input } from "../../components/ui/Input"
import { TextArea } from "../../components/ui/TextArea"
import type { CreateWarmingRoomRequest } from "../../lib/types"
import { TemperatureField } from "./shared"

interface AiFieldsProps {
  form: CreateWarmingRoomRequest
  onChange: (patch: Partial<CreateWarmingRoomRequest>) => void
}

/** The settings of the AI replies of a room, with the switch that turns them on. */
export function AiFields({ form, onChange }: AiFieldsProps) {
  return (
    <>
      <CheckField checked={form.aiEnabled || false} onChange={(aiEnabled) => onChange({ aiEnabled })}>Enable AI Replies</CheckField>
      {form.aiEnabled && (
        <div className="space-y-3 pl-6">
          <Input label="Gemini Model" value={form.aiModel || ""} onChange={(e) => onChange({ aiModel: e.target.value })} />
          <TextArea label="System Prompt" value={form.aiSystemPrompt || ""} onChange={(e) => onChange({ aiSystemPrompt: e.target.value })}
            className="h-20" placeholder="You are a friendly assistant..." />
          <div className="grid grid-cols-2 gap-3">
            <TemperatureField value={form.aiTemperature ?? 0.7} onChange={(aiTemperature) => onChange({ aiTemperature })} />
            <Input label="Max Tokens" type="number" value={form.aiMaxTokens ?? 150} onChange={(e) => onChange({ aiMaxTokens: parseInt(e.target.value) || 150 })} />
          </div>
          <CheckField checked={form.fallbackToScript ?? true} onChange={(fallbackToScript) => onChange({ fallbackToScript })}>Use the script when the AI fails</CheckField>
        </div>
      )}
    </>
  )
}
