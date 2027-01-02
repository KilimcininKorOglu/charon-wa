import { Button } from "../../components/ui/Button"
import { CheckField } from "../../components/ui/CheckField"
import { CreatePanel } from "../../components/ui/CreatePanel"
import { Input } from "../../components/ui/Input"
import { InstanceSelect } from "../../components/ui/InstanceSelect"
import { PhoneInput } from "../../components/ui/PhoneInput"
import { SegmentedButtons } from "../../components/ui/SegmentedButtons"
import type { CreateWarmingRoomRequest, Instance, WarmingScript } from "../../lib/types"
import { AiFields } from "./AiFields"
import { roomTypes } from "./labels"
import { ScriptSelect } from "./shared"
import type { Rooms } from "./useRooms"

interface FieldsProps {
  form: CreateWarmingRoomRequest
  onChange: (patch: Partial<CreateWarmingRoomRequest>) => void
}

const typeOptions = [
  { value: "BOT_VS_BOT", label: roomTypes.BOT_VS_BOT },
  { value: "HUMAN_VS_BOT", label: roomTypes.HUMAN_VS_BOT },
] as const

function TypeStep({ form, onChange, instances, onNext }: FieldsProps & { instances: Instance[]; onNext: () => void }) {
  return (
    <>
      <Input label="Room Name" value={form.name} onChange={(e) => onChange({ name: e.target.value })} />
      <SegmentedButtons label="Room Type" showLabel fill options={typeOptions} value={form.roomType} onChange={(roomType) => onChange({ roomType })} />
      <InstanceSelect label="Sender Instance" size="md" instances={instances} value={form.senderInstanceId} onChange={(senderInstanceId) => onChange({ senderInstanceId })} />
      <Button onClick={onNext} disabled={!form.name || !form.senderInstanceId}>Next</Button>
    </>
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
      <AiFields form={form} onChange={onChange} />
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
  const botOnly = form.roomType === "BOT_VS_BOT"
  return (
    <>
      {botOnly
        ? <InstanceSelect label="Receiver Instance" size="md" instances={instances.filter(i => i.instanceId !== form.senderInstanceId)}
            value={form.receiverInstanceId ?? ""} onChange={(receiverInstanceId) => onChange({ receiverInstanceId })} />
        : <HumanFields form={form} onChange={onChange} />}
      <ScriptSelect scripts={scripts} value={form.scriptId} onChange={(scriptId) => onChange({ scriptId })} />
      <div className="flex gap-2">
        <Button variant="ghost" onClick={onBack}>Back</Button>
        <Button onClick={onNext} disabled={botOnly && !form.receiverInstanceId}>Next</Button>
      </div>
    </>
  )
}

function Summary({ form }: { form: CreateWarmingRoomRequest }) {
  const botOnly = form.roomType === "BOT_VS_BOT"
  const rows = [
    ["Name", form.name],
    ["Type", roomTypes[form.roomType]],
    ["Sender", form.senderInstanceId],
    botOnly ? ["Receiver", form.receiverInstanceId] : ["Whitelisted", form.whitelistedNumber],
    ["Interval", `${form.intervalMinSeconds}-${form.intervalMaxSeconds}s`],
    ["AI", form.aiEnabled ? form.aiModel : "Off"],
  ]
  return (
    <dl className="bg-bg-primary p-3 text-xs space-y-1">
      {rows.map(([name, value]) => (
        <div key={name} className="flex gap-2"><dt className="text-cyber-green-muted">{name}:</dt><dd className="text-cyber-green break-all">{value}</dd></div>
      ))}
    </dl>
  )
}

interface ConfirmStepProps extends FieldsProps {
  creating: boolean
  onBack: () => void
  onCreate: () => void
}

function ConfirmStep({ form, onChange, creating, onBack, onCreate }: ConfirmStepProps) {
  return (
    <>
      <div className="grid grid-cols-2 gap-3">
        <Input label="Interval Min (s)" type="number" value={form.intervalMinSeconds} onChange={(e) => onChange({ intervalMinSeconds: parseInt(e.target.value) || 0 })} />
        <Input label="Interval Max (s)" type="number" value={form.intervalMaxSeconds} onChange={(e) => onChange({ intervalMaxSeconds: parseInt(e.target.value) || 0 })} />
      </div>
      <CheckField checked={form.sendRealMessage} onChange={(sendRealMessage) => onChange({ sendRealMessage })}>
        Send real messages. Without this the room only simulates them.
      </CheckField>
      <Summary form={form} />
      <div className="flex gap-2">
        <Button variant="ghost" onClick={onBack}>Back</Button>
        <Button onClick={onCreate} loading={creating}>Create Room</Button>
      </div>
    </>
  )
}

/** Creates a room in three steps: type, configuration, timing. */
export function RoomWizard({ rooms, instances, scripts }: { rooms: Rooms; instances: Instance[]; scripts: WarmingScript[] }) {
  const { wizardStep, setWizardStep } = rooms
  const fields = { form: rooms.roomForm, onChange: rooms.changeRoomForm }
  return (
    <CreatePanel title={`Create Room (step ${wizardStep} of 3)`} onClose={rooms.closeWizard}>
      {wizardStep === 1 && <TypeStep {...fields} instances={instances} onNext={() => setWizardStep(2)} />}
      {wizardStep === 2 && <ConfigStep {...fields} instances={instances} scripts={scripts} onBack={() => setWizardStep(1)} onNext={() => setWizardStep(3)} />}
      {wizardStep === 3 && <ConfirmStep {...fields} creating={rooms.creating} onBack={() => setWizardStep(2)} onCreate={rooms.createRoom} />}
    </CreatePanel>
  )
}
