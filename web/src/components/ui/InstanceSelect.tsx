import { formatPhoneDisplay } from "../../lib/phone"
import type { Instance } from "../../lib/types"
import type { FieldSize } from "./fieldStyles"
import { Select } from "./Select"

interface InstanceSelectProps {
  label: string
  instances: Instance[]
  value: string
  onChange: (instanceId: string) => void
  size?: FieldSize
  className?: string
}

/** Chooses an instance by its ID and phone number. */
export function InstanceSelect({ label, instances, value, onChange, size = "sm", className }: InstanceSelectProps) {
  return (
    <Select label={label} size={size} value={value} onChange={(e) => onChange(e.target.value)} className={className}>
      <option value="">Select instance</option>
      {instances.map((inst) => (
        <option key={inst.instanceId} value={inst.instanceId}>{inst.instanceId} {inst.phoneNumber ? `(${formatPhoneDisplay(inst.phoneNumber)})` : ""}</option>
      ))}
    </Select>
  )
}
