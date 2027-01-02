import { useMemo } from "react"
import { countryOptions } from "../../lib/phone"
import { Select } from "./Select"

interface CountrySelectProps {
  value: string
  onChange: (value: string) => void
  label: string
  /** Text of the empty option. Selecting it clears the value. */
  emptyLabel: string
  disabled?: boolean
}

/**
 * Country picker for the two region settings. It lists the same countries as
 * PhoneInput but carries an empty option, because both settings accept "not
 * set": a user then follows the system default, and the system then requires a
 * country code on every number.
 */
export function CountrySelect({ value, onChange, label, emptyLabel, disabled }: CountrySelectProps) {
  const countries = useMemo(() => countryOptions(), [])
  return (
    <Select label={label} value={value} disabled={disabled} onChange={(e) => onChange(e.target.value)}>
      <option value="">{emptyLabel}</option>
      {countries.map((option) => (
        <option key={option.code} value={option.code}>
          {option.label} ({option.code} +{option.callingCode})
        </option>
      ))}
    </Select>
  )
}
