import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { CheckField } from "../../components/ui/CheckField"
import { IconButton } from "../../components/ui/IconButton"
import { Input } from "../../components/ui/Input"
import { InstanceSelect } from "../../components/ui/InstanceSelect"
import { LoadError } from "../../components/ui/LoadError"
import { PhoneInput } from "../../components/ui/PhoneInput"
import { SegmentedButtons } from "../../components/ui/SegmentedButtons"
import {
  Send,
  Smartphone,
  Phone,
  Users as UsersIcon,
  User as UserIcon,
  CheckCircle,
  X,
} from "lucide-react"
import { formatPhoneDisplay, storedPhoneToInput } from "../../lib/phone"
import type { Contact, Instance } from "../../lib/types"
import { chatKey, type LeftTab, type Recipient, type Sender, type SendMode } from "./chat"
import type { Directory } from "./useDirectory"
import { useNumberCheck, type NumberCheck } from "./useNumberCheck"

type Unread = Record<string, number>
type SelectChat = (address: string, name: string, isGroup: boolean) => void

const modes = [
  { value: "instance", label: <><Smartphone size={12} /> By Instance</> },
  { value: "phone", label: <><Phone size={12} /> By Phone</> },
] as const

const instanceTabs = [
  { value: "contacts", label: "Contacts" },
  { value: "groups", label: "Groups" },
  { value: "check", label: "Check" },
] as const

const phoneTabs = [
  { value: "groups", label: "Groups" },
  { value: "manual", label: "Manual" },
] as const

function UnreadBadge({ count }: { count?: number }) {
  return count ? <span className="ml-auto shrink-0" title={`${count} unread`}><Badge variant="success">{count}</Badge></span> : null
}

function CurrentRecipient({ recipient, onClear }: { recipient: Recipient; onClear: () => void }) {
  return (
    <Card padding="sm" className="border-cyber-green/20 flex items-center justify-between gap-2">
      <div className="min-w-0">
        <p className="text-xs text-cyber-green font-bold truncate">{recipient.name || recipient.address}</p>
        <p className="text-xs text-cyber-green-muted">{recipient.isGroup ? "Group" : "Contact"}</p>
      </div>
      <IconButton onClick={onClear} title="Clear the recipient"><X size={14} /></IconButton>
    </Card>
  )
}

interface ChatRowProps {
  name: string
  detail: string
  isGroup: boolean
  active: boolean
  unread?: number
  onClick: () => void
}

function ChatRow({ name, detail, isGroup, active, unread, onClick }: ChatRowProps) {
  const Icon = isGroup ? UsersIcon : UserIcon
  return (
    <button type="button" onClick={onClick} aria-current={active}
      className={`w-full text-left px-2 py-1.5 text-xs hover:bg-bg-hover transition-colors cursor-pointer flex items-center gap-2 border-l-2 ${active ? "bg-cyber-green/5 border-cyber-green" : "border-transparent"}`}>
      <Icon size={12} className="text-cyber-green-muted shrink-0" />
      <div className="min-w-0">
        <p className="text-cyber-green truncate">{name}</p>
        <p className="text-cyber-green-muted truncate">{detail}</p>
      </div>
      <UnreadBadge count={unread} />
    </button>
  )
}

interface ListProps {
  directory: Directory
  activeAddress: string
  unread: Unread
  onSelect: SelectChat
}

/** Stands in for a list that has no rows, or gives nothing. */
function EmptyList({ list, text }: { list: Directory["contacts"] | Directory["groups"]; text: string }) {
  if (list.error) return <LoadError message={list.error} onRetry={list.reload} />
  return <p className="text-cyber-green-muted text-xs p-2">{list.loading ? "Loading..." : text}</p>
}

function ContactsTab({ directory, activeAddress, unread, onSelect }: ListProps) {
  const contacts = (directory.contacts.data?.contacts ?? []).filter((c) => !c.isGroup)
  const addressOf = (contact: Contact) => contact.phoneNumber ? storedPhoneToInput(contact.phoneNumber) : contact.jid
  return (
    <>
      <Input type="search" size="sm" aria-label="Search contacts" placeholder="Search contacts..." value={directory.contactSearch}
        onChange={(e) => directory.setContactSearch(e.target.value)} />
      <div className="flex-1 min-h-0 overflow-y-auto">
        {contacts.length === 0 ? <EmptyList list={directory.contacts} text="No contacts found" /> : contacts.map((c) => {
          const address = addressOf(c)
          const name = c.name || c.phoneNumber
          return <ChatRow key={c.jid} name={name} detail={formatPhoneDisplay(c.phoneNumber)} isGroup={false} active={activeAddress === address}
            unread={unread[chatKey(address)]} onClick={() => onSelect(address, name, false)} />
        })}
      </div>
    </>
  )
}

function GroupsTab({ directory, activeAddress, unread, onSelect }: ListProps) {
  const groups = directory.groups.data?.groups ?? []
  return (
    <div className="flex-1 min-h-0 overflow-y-auto">
      {groups.length === 0 ? <EmptyList list={directory.groups} text="No groups found" /> : groups.map((g) => (
        <ChatRow key={g.jid} name={g.name} detail={`${g.participants} members`} isGroup active={activeAddress === g.jid}
          unread={unread[g.jid]} onClick={() => onSelect(g.jid, g.name, true)} />
      ))}
    </div>
  )
}

function CheckTab({ numberCheck, onSelect }: { numberCheck: NumberCheck; onSelect: SelectChat }) {
  const { phone, changePhone, result, checking, error, check } = numberCheck
  return (
    <div className="space-y-3">
      <PhoneInput label="Number to check" size="sm" value={phone} error={error} onChange={changePhone} />
      <Button size="sm" onClick={check} loading={checking} disabled={!phone}><CheckCircle size={12} className="mr-1.5" /> Check the number</Button>
      {result && (
        <div className="space-y-2">
          <Badge variant={result.isRegistered ? "success" : "danger"}>{result.isRegistered ? "Registered" : "Not Found"}</Badge>
          {result.isRegistered && (
            <>
              <p className="text-xs text-cyber-green-muted break-all">{result.jid}</p>
              <Button size="sm" variant="outline" onClick={() => onSelect(phone, phone, false)}>
                <Send size={12} className="mr-1.5" /> Message
              </Button>
            </>
          )}
        </div>
      )}
    </div>
  )
}

interface ManualTabProps {
  recipient: Recipient
  onChange: (recipient: Recipient) => void
  onOpenChat: () => void
}

function ManualTab({ recipient, onChange, onOpenChat }: ManualTabProps) {
  const setAddress = (address: string) => onChange({ ...recipient, address, name: "" })
  return (
    <div className="space-y-2">
      {/* A group JID is not a phone number, so it keeps the raw input. */}
      {recipient.isGroup
        ? <Input label="Recipient" size="sm" value={recipient.address} onChange={(e) => setAddress(e.target.value)} placeholder="120363xxxxxxxxxxxx@g.us" />
        : <PhoneInput label="Recipient" size="sm" value={recipient.address} onChange={setAddress} />}
      <CheckField checked={recipient.isGroup} onChange={(isGroup) => onChange({ address: "", name: "", isGroup })}>Group Message</CheckField>
      <Button size="sm" className="lg:hidden" onClick={onOpenChat} disabled={!recipient.address}>Write a message</Button>
    </div>
  )
}

function StatusLine({ sender, wsConnected, messageCount }: { sender: Sender; wsConnected: boolean; messageCount: number }) {
  if (sender.mode === "phone") {
    return sender.phone ? <p className="text-xs text-cyber-green-muted">Sending via phone: {sender.phone}</p> : null
  }
  const idleText = sender.instanceId ? "Connecting..." : "Idle"
  return (
    <div className="flex items-center gap-2">
      <span className={`w-1.5 h-1.5 rounded-full ${wsConnected ? "bg-cyber-green" : "bg-cyber-green-muted"}`} />
      <span className="text-xs text-cyber-green-muted">{wsConnected ? "Live" : idleText}</span>
      {messageCount > 0 && <Badge variant="info" className="ml-auto">{messageCount}</Badge>}
    </div>
  )
}

interface SidePanelProps {
  sender: Sender
  onModeSwitch: (mode: SendMode) => void
  instances: Instance[]
  onInstance: (id: string) => void
  onSenderPhone: (phone: string) => void
  recipient: Recipient
  onRecipient: (recipient: Recipient) => void
  onSelect: SelectChat
  /** Shows the chat on a narrow window, which has no room for both sides. */
  onOpenChat: () => void
  tab: LeftTab
  onTab: (tab: LeftTab) => void
  directory: Directory
  unread: Unread
  wsConnected: boolean
  messageCount: number
}

function InstanceTabs({ sender, recipient, onSelect, tab, onTab, directory, unread, numberCheck }: SidePanelProps & { numberCheck: NumberCheck }) {
  if (!sender.instanceId) return null
  const list = { directory, activeAddress: recipient.address, unread, onSelect }
  return (
    <>
      <SegmentedButtons<LeftTab> label="Recipients" options={instanceTabs} value={tab} onChange={onTab} fill />
      {tab === "contacts" && <ContactsTab {...list} />}
      {tab === "groups" && <GroupsTab {...list} />}
      {tab === "check" && <CheckTab numberCheck={numberCheck} onSelect={onSelect} />}
    </>
  )
}

function PhoneTabs({ sender, recipient, onRecipient, onOpenChat, onSelect, tab, onTab, directory, unread }: SidePanelProps) {
  if (!sender.phone) return null
  return (
    <>
      <SegmentedButtons<LeftTab> label="Recipients" options={phoneTabs} value={tab} onChange={onTab} fill />
      {tab === "groups" && <GroupsTab directory={directory} activeAddress={recipient.address} unread={unread} onSelect={onSelect} />}
      {tab === "manual" && <ManualTab recipient={recipient} onChange={onRecipient} onOpenChat={onOpenChat} />}
    </>
  )
}

/** The left side: who sends, who receives, and the connection state. */
export function SidePanel(props: SidePanelProps) {
  const { sender, recipient } = props
  const byInstance = sender.mode === "instance"
  // The result stays while another tab is open, so the state lives here.
  const numberCheck = useNumberCheck(sender.instanceId)

  return (
    <div className="h-full flex flex-col gap-3">
      <h1 className="text-xl font-bold text-cyber-green">Messages</h1>

      <SegmentedButtons label="Sender" options={modes} value={sender.mode} onChange={props.onModeSwitch} fill />

      {byInstance
        ? <InstanceSelect label="Instance" instances={props.instances} value={sender.instanceId} onChange={props.onInstance} />
        : <PhoneInput label="Sender Phone Number" size="sm" value={sender.phone} onChange={props.onSenderPhone} />}

      {recipient.address && <CurrentRecipient recipient={recipient} onClear={() => props.onRecipient({ address: "", name: "", isGroup: false })} />}

      {byInstance ? <InstanceTabs {...props} numberCheck={numberCheck} /> : <PhoneTabs {...props} />}

      <div className="mt-auto">
        <StatusLine sender={sender} wsConnected={props.wsConnected} messageCount={props.messageCount} />
      </div>
    </div>
  )
}
