import { X } from "lucide-react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { Input } from "../../components/ui/Input"
import { PhoneInput } from "../../components/ui/PhoneInput"
import { formatPhoneDisplay } from "../../lib/phone"
import type { CreateWarmingRoomRequest, Instance, WarmingScript } from "../../lib/types"
import { selectClass } from "./forms"
import { CheckField, FieldLabel, ScriptSelect } from "./shared"
import type { Rooms } from "./useRooms"

interface FieldsProps {
  form: CreateWarmingRoomRequest
  onChange: (patch: Partial<CreateWarmingRoomRequest>) => void
}

function TypeStep({ form, onChange, instances, onNext }: FieldsProps & { instances: Instance[]; onNext: () => void }) {
  return (
    <div className="space-y-3">
      <Input label="Room Name" value={form.name} onChange={(e) => onChange({ name: e.target.value })} />
      <div>
        <FieldLabel>Room Type</FieldLabel>
        <div className="flex gap-3">
          {(["BOT_VS_BOT", "HUMAN_VS_BOT"] as const).map(t => (
            <button key={t} onClick={() => onChange({ roomType: t })}
              className={`flex-1 py-2 text-xs border font-mono cursor-pointer transition-all ${form.roomType === t ? "border-cyber-green bg-cyber-green/10 text-cyber-green" : "border-border text-cyber-green-muted hover:border-cyber-green/30"}`}>{t}</button>
          ))}
        </div>
      </div>
      <div>
        <FieldLabel>Sender Instance</FieldLabel>
        <select value={form.senderInstanceId} onChange={(e) => onChange({ senderInstanceId: e.target.value })} className={selectClass}>
          <option value="">Select</option>
          {instances.map(i => <option key={i.instanceId} value={i.instanceId}>{i.instanceId} {i.phoneNumber ? `(${formatPhoneDisplay(i.phoneNumber)})` : ""}</option>)}
        </select>
      </div>
      <Button onClick={onNext} disabled={!form.name || !form.senderInstanceId}>Next</Button>
    </div>
  )
}

function ReceiverField({ form, onChange, instances }: FieldsProps & { instances: Instance[] }) {
  return (
    <div>
      <FieldLabel>Receiver Instance</FieldLabel>
      <select value={form.receiverInstanceId} onChange={(e) => onChange({ receiverInstanceId: e.target.value })} className={selectClass}>
        <option value="">Select</option>
        {instances.filter(i => i.instanceId !== form.senderInstanceId).map(i => <option key={i.instanceId} value={i.instanceId}>{i.instanceId}</option>)}
      </select>
    </div>
  )
}

function AiFields({ form, onChange }: FieldsProps) {
  return (
    <div className="space-y-3 pl-4 border-l-2 border-cyber-green/20">
      <div className="grid grid-cols-2 gap-3">
        <Input label="AI Provider" value={form.aiProvider || "gemini"} onChange={(e) => onChange({ aiProvider: e.target.value })} />
        <Input label="AI Model" value={form.aiModel || ""} onChange={(e) => onChange({ aiModel: e.target.value })} />
      </div>
      <div>
        <FieldLabel>System Prompt</FieldLabel>
        <textarea value={form.aiSystemPrompt || ""} onChange={(e) => onChange({ aiSystemPrompt: e.target.value })}
          className="w-full bg-bg-input border border-border text-cyber-green px-3 py-2 text-xs font-mono focus:outline-none focus:border-cyber-green/50 h-20 resize-y" placeholder="You are a friendly assistant..." />
      </div>
      <div className="grid grid-cols-2 gap-3">
        <Input label="Temperature" type="number" value={form.aiTemperature || 0.7} onChange={(e) => onChange({ aiTemperature: parseFloat(e.target.value) || 0.7 })} />
        <Input label="Max Tokens" type="number" value={form.aiMaxTokens || 150} onChange={(e) => onChange({ aiMaxTokens: parseInt(e.target.value) || 150 })} />
      </div>
      <CheckField checked={form.fallbackToScript || false} onChange={(checked) => onChange({ fallbackToScript: checked })}>
        Fallback to Script on AI Error
      </CheckField>
    </div>
  )
}

function HumanFields({ form, onChange }: FieldsProps) {
  return (
    <>
      <PhoneInput label="Whitelisted Number" value={form.whitelistedNumber || ""} onChange={(value) => onChange({ whitelistedNumber: value })} />
      <div className="grid grid-cols-2 gap-3">
        <Input label="Reply Delay Min (s)" type="number" value={form.replyDelayMin || 10} onChange={(e) => onChange({ replyDelayMin: parseInt(e.target.value) || 0 })} />
        <Input label="Reply Delay Max (s)" type="number" value={form.replyDelayMax || 60} onChange={(e) => onChange({ replyDelayMax: parseInt(e.target.value) || 0 })} />
      </div>
      <CheckField checked={form.aiEnabled || false} onChange={(checked) => onChange({ aiEnabled: checked })}>
        Enable AI Replies
      </CheckField>
      {form.aiEnabled && <AiFields form={form} onChange={onChange} />}
    </>
  )
}

interface ConfigStepProps extends FieldsProps {
  instances: Instance[]
  scripts: WarmingScript[]
  onBack: () => void
  onNext: () => void
}

function ConfigStep({ form, onChange, instances, scripts, onBack, onNext }: ConfigStepProps) {
  return (
    <div className="space-y-3">
      {form.roomType === "BOT_VS_BOT" && <ReceiverField form={form} onChange={onChange} instances={instances} />}
      {form.roomType === "HUMAN_VS_BOT" && <HumanFields form={form} onChange={onChange} />}
      <ScriptSelect scripts={scripts} value={form.scriptId} onChange={(scriptId) => onChange({ scriptId })} />
      <div className="flex gap-2">
        <Button variant="ghost" onClick={onBack}>Back</Button>
        <Button onClick={onNext} disabled={form.roomType === "BOT_VS_BOT" && !form.receiverInstanceId}>Next</Button>
      </div>
    </div>
  )
}

function Summary({ form }: { form: CreateWarmingRoomRequest }) {
  return (
    <Card className="bg-bg-primary text-xs space-y-1">
      <p className="text-cyber-green-dim font-bold uppercase mb-2">Summary</p>
      <p><span className="text-cyber-green-muted">Name:</span> <span className="text-cyber-green">{form.name}</span></p>
      <p><span className="text-cyber-green-muted">Type:</span> <Badge variant="info">{form.roomType}</Badge></p>
      <p><span className="text-cyber-green-muted">Sender:</span> <span className="text-cyber-green font-mono">{form.senderInstanceId}</span></p>
      {form.roomType === "BOT_VS_BOT" && <p><span className="text-cyber-green-muted">Receiver:</span> <span className="text-cyber-green font-mono">{form.receiverInstanceId}</span></p>}
      {form.roomType === "HUMAN_VS_BOT" && <p><span className="text-cyber-green-muted">Whitelisted:</span> <span className="text-cyber-green">{form.whitelistedNumber}</span></p>}
      <p><span className="text-cyber-green-muted">Interval:</span> <span className="text-cyber-green">{form.intervalMinSeconds}-{form.intervalMaxSeconds}s</span></p>
      {form.aiEnabled && <p><span className="text-cyber-green-muted">AI:</span> <Badge variant="success">Enabled</Badge> {form.aiProvider}/{form.aiModel}</p>}
    </Card>
  )
}

interface ConfirmStepProps extends FieldsProps {
  creating: boolean
  onBack: () => void
  onCreate: () => void
}

function ConfirmStep({ form, onChange, creating, onBack, onCreate }: ConfirmStepProps) {
  return (
    <div className="space-y-3">
      <div className="grid grid-cols-2 gap-3">
        <Input label="Interval Min (s)" type="number" value={form.intervalMinSeconds} onChange={(e) => onChange({ intervalMinSeconds: parseInt(e.target.value) || 0 })} />
        <Input label="Interval Max (s)" type="number" value={form.intervalMaxSeconds} onChange={(e) => onChange({ intervalMaxSeconds: parseInt(e.target.value) || 0 })} />
      </div>
      <CheckField checked={form.sendRealMessage} onChange={(checked) => onChange({ sendRealMessage: checked })}>
        Send Real Messages (uncheck for simulation/dry-run)
      </CheckField>
      <Summary form={form} />
      <div className="flex gap-2">
        <Button variant="ghost" onClick={onBack}>Back</Button>
        <Button onClick={onCreate} loading={creating}>Create Room</Button>
      </div>
    </div>
  )
}

/** Creates a room in three steps: type, configuration, timing. */
export function RoomWizard({ rooms, instances, scripts }: { rooms: Rooms; instances: Instance[]; scripts: WarmingScript[] }) {
  const { wizardStep, setWizardStep } = rooms
  const fields = { form: rooms.roomForm, onChange: rooms.changeRoomForm }
  return (
    <Card className="mb-6 border-cyber-green/20">
      <div className="flex items-center justify-between mb-4">
        <h3 className="text-sm font-bold text-cyber-green-dim uppercase">Create Room — Step {wizardStep}/3</h3>
        <button onClick={rooms.closeWizard} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer"><X size={16} /></button>
      </div>
      {wizardStep === 1 && <TypeStep {...fields} instances={instances} onNext={() => setWizardStep(2)} />}
      {wizardStep === 2 && <ConfigStep {...fields} instances={instances} scripts={scripts} onBack={() => setWizardStep(1)} onNext={() => setWizardStep(3)} />}
      {wizardStep === 3 && <ConfirmStep {...fields} creating={rooms.creating} onBack={() => setWizardStep(2)} onCreate={rooms.createRoom} />}
    </Card>
  )
}
