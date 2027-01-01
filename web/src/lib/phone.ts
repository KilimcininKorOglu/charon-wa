import { useEffect, useSyncExternalStore } from "react"
import {
  AsYouType,
  getCountries,
  getCountryCallingCode,
  getExampleNumber,
  parsePhoneNumberFromString,
  type CountryCode,
} from "libphonenumber-js/max"
import examples from "libphonenumber-js/mobile/examples"
import api from "./api"
import { useAuthStore } from "../stores/authStore"

/**
 * Used until `GET /api/system/phone-config` answers, and kept if it never does.
 * The app must stay usable when the endpoint is missing, so this is a fallback,
 * not a configuration value.
 */
const FALLBACK_REGION: CountryCode = "TR"

/**
 * Shortest bare digit run that may be read as a full international number.
 * Mirrors minBareInternationalLength in internal/helper/phone.go; below it a
 * national number can read as a valid foreign one by accident.
 */
const MIN_BARE_INTERNATIONAL_LENGTH = 11

/** Result of interpreting whatever the operator typed. */
export interface ParsedPhone {
  /**
   * "+"-prefixed E.164, empty when the number is invalid. Every request body and
   * URL segment uses this form. The backend stores bare digits, but it reads
   * bare digits in a request as a national number of its region first.
   */
  e164: string
  /** The country the number belongs to, when it could be determined. */
  country?: CountryCode
  /** National format, for display only. */
  national: string
  isValid: boolean
}

const EMPTY_PARSE: ParsedPhone = { e164: "", national: "", isValid: false }

function isAllDigits(value: string): boolean {
  return value.length > 0 && /^\d+$/.test(value)
}

/**
 * Interprets an operator-typed number, trying the same things the backend does
 * and in the same order.
 *
 * 1. A "+" or "00" prefix is an international number, whatever the region is.
 * 2. Otherwise it is a national number of `region`.
 * 3. A bare digit run of at least 11 digits that is not valid nationally is
 *    retried as an international number, so "628123456789" still works in a
 *    Turkish deployment.
 */
export function parseFlexible(raw: string, region: CountryCode): ParsedPhone {
  const trimmed = raw.trim()
  if (trimmed === "") return EMPTY_PARSE

  const national = parsePhoneNumberFromString(trimmed, region)
  if (national?.isValid()) return toParsedPhone(national)

  if (isAllDigits(trimmed) && trimmed.length >= MIN_BARE_INTERNATIONAL_LENGTH) {
    const international = parsePhoneNumberFromString(`+${trimmed}`)
    if (international?.isValid()) return toParsedPhone(international)
  }

  return EMPTY_PARSE
}

function toParsedPhone(parsed: ReturnType<typeof parsePhoneNumberFromString>): ParsedPhone {
  if (!parsed) return EMPTY_PARSE
  return {
    e164: parsed.number,
    country: parsed.country,
    national: parsed.formatNational(),
    isValid: true,
  }
}

/**
 * Human-readable form of a stored value, for read-only views only.
 *
 * Falls back to the raw string whenever it cannot be parsed, which is the normal
 * case for a LID, a group id, or free-form operator text. Never apply it to a
 * form value, a request body or a URL segment.
 */
export function formatPhoneDisplay(raw: string): string {
  const trimmed = (raw ?? "").trim()
  if (trimmed === "") return raw

  const parsed = parsePhoneNumberFromString(trimmed.startsWith("+") ? trimmed : `+${trimmed}`)
  if (!parsed?.isValid()) return raw

  return parsed.formatInternational()
}

/**
 * The form of a stored number for a request body or a phone field. A value that
 * is no phone number, such as a LID, stays as it is.
 */
export function storedPhoneToInput(stored: string): string {
  const international = `+${stored}`
  return parsePhoneNumberFromString(international)?.isValid() ? international : stored
}

/** Live formatting while typing, in the given region. */
export function formatAsYouType(raw: string, region: CountryCode): string {
  return new AsYouType(region).input(raw)
}

/** Placeholder for the selected country, so the expected shape is visible. */
export function examplePlaceholder(region: CountryCode): string {
  return getExampleNumber(region, examples)?.formatNational() ?? ""
}

const displayNames =
  typeof Intl !== "undefined" && "DisplayNames" in Intl
    ? new Intl.DisplayNames(undefined, { type: "region" })
    : undefined

export interface CountryOption {
  code: CountryCode
  callingCode: string
  label: string
}

/** Every supported country, sorted by its localised name. */
export function countryOptions(): CountryOption[] {
  return getCountries()
    .map((code) => ({
      code,
      callingCode: getCountryCallingCode(code),
      label: displayNames?.of(code) ?? code,
    }))
    .sort((a, b) => a.label.localeCompare(b.label))
}

/**
 * The deployment-wide region an admin set, shared by every mounted PhoneInput.
 * It is kept at module scope so mounting several fields costs one request, and
 * published through useSyncExternalStore so a save updates all of them at once.
 */
let systemRegion: CountryCode = FALLBACK_REGION
let systemRegionPromise: Promise<void> | undefined
const systemRegionListeners = new Set<() => void>()

function publishSystemRegion(next: CountryCode) {
  if (next === systemRegion) return
  systemRegion = next
  systemRegionListeners.forEach((notify) => notify())
}

function loadSystemRegion(): Promise<void> {
  if (!systemRegionPromise) {
    systemRegionPromise = api
      .get("/api/system/phone-config")
      .then((res) => {
        const region = res.data?.data?.defaultRegion
        // An empty region means the server requires a country code on every
        // number. The field still needs a country to preselect, so the fallback
        // stands in for the selector only.
        if (typeof region === "string" && region !== "") {
          publishSystemRegion(region as CountryCode)
        }
      })
      .catch(() => {
        // Leave the fallback in place: a missing endpoint must not break the form.
        // The next phone field that opens asks again.
        systemRegionPromise = undefined
      })
  }
  return systemRegionPromise
}

/**
 * Re-reads the system region. Call it after an admin saves, so open phone
 * fields follow the new value without a reload.
 */
export function reloadSystemRegion(): Promise<void> {
  systemRegionPromise = undefined
  return loadSystemRegion()
}

function subscribeSystemRegion(notify: () => void): () => void {
  systemRegionListeners.add(notify)
  return () => {
    systemRegionListeners.delete(notify)
  }
}

/** The deployment-wide region, as the admin set it. */
export function useSystemRegion(): CountryCode {
  const region = useSyncExternalStore(
    subscribeSystemRegion,
    () => systemRegion,
    () => systemRegion
  )

  useEffect(() => {
    void loadSystemRegion()
  }, [])

  return region
}

/**
 * The region a phone field preselects: the user's own preference when they set
 * one, otherwise the deployment-wide value.
 *
 * This only decides how a number typed without a country code is read locally.
 * The field always sends full E.164 digits, so a user whose preference differs
 * from the server's region still gets their number accepted.
 */
export function useDefaultRegion(): CountryCode {
  const systemDefault = useSystemRegion()
  const userRegion = useAuthStore((state) => state.user?.phone_default_region)

  if (userRegion && userRegion !== "") {
    return userRegion as CountryCode
  }
  return systemDefault
}
