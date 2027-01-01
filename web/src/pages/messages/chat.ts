export interface ChatMessage {
  id: string
  /** The chat that holds the message, as chatKey() gives it. */
  chat: string
  from: string
  message: string
  fromMe: boolean
  timestamp: number
  pushName?: string
}

export interface Recipient {
  /** A phone number, or the JID of a group. */
  address: string
  name: string
  isGroup: boolean
}

export type LeftTab = "contacts" | "groups" | "check" | "manual"
export type SendMode = "instance" | "phone"

/** The account that sends: an instance, or the phone number of one. */
export interface Sender {
  mode: SendMode
  instanceId: string
  phone: string
}

/** Gives a phone number and its WhatsApp address the same key. Other addresses, such as a group, stay as they are. */
export function chatKey(address: string): string {
  return /@(?!s\.whatsapp\.net)/.test(address) ? address : address.split("@")[0].replace(/\D/g, "")
}

/** The API names the recipient of a group message differently. */
export function recipientField(isGroup: boolean): "groupJid" | "to" {
  return isGroup ? "groupJid" : "to"
}

export function textEndpoint(sender: Sender, isGroup: boolean): string {
  if (sender.mode === "phone") {
    // The phone is "+" and digits. The server does not decode an encoded "+".
    return isGroup ? `/api/send-group/by-number/${sender.phone}` : `/api/by-number/${sender.phone}`
  }
  return isGroup ? `/api/send-group/${sender.instanceId}` : `/api/send/${sender.instanceId}`
}

export function mediaUrlEndpoint(sender: Sender, isGroup: boolean): string {
  return `${textEndpoint(sender, isGroup)}/media-url`
}

/** Only the route of a phone number to a person ends with media-file. */
export function mediaFileEndpoint(sender: Sender, isGroup: boolean): string {
  const suffix = sender.mode === "phone" && !isGroup ? "media-file" : "media"
  return `${textEndpoint(sender, isGroup)}/${suffix}`
}
