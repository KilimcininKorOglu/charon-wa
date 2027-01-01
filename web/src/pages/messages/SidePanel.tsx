import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { PhoneInput } from "../../components/ui/PhoneInput"
import {
  Send,
  Smartphone,
  Phone,
  ChevronDown,
  Users as UsersIcon,
  User as UserIcon,
  Search,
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

const tabClass = (active: boolean) =>
  `flex-1 py-1.5 text-[10px] text-center cursor-pointer transition-colors ${active ? "text-cyber-green border-b border-cyber-green" : "text-cyber-green-muted border-b border-transparent hover:text-cyber-green"}`

const modeClass = (active: boolean) =>
  `flex-1 py-1.5 text-[10px] text-center cursor-pointer transition-colors flex items-center justify-center gap-1 ${active ? "text-cyber-green bg-cyber-green/10 border-b-2 border-cyber-green" : "text-cyber-green-muted hover:text-cyber-green"}`

const rowClass = (active: boolean) =>
  `w-full text-left px-2 py-1.5 text-xs hover:bg-bg-hover transition-colors cursor-pointer flex items-center gap-2 ${active ? "bg-cyber-green/5 border-l-2 border-cyber-green" : "border-l-2 border-transparent"}`

function UnreadBadge({ count }: { count?: number }) {
  return count ? <span className="ml-auto shrink-0" title={`${count} unread`}><Badge variant="success">{count}</Badge></span> : null
}

function InstanceSelect({ instances, value, onChange }: { instances: Instance[]; value: string; onChange: (id: string) => void }) {
  return (
    <Card className="p-3">
      <label className="text-[10px] text-cyber-green-dim uppercase tracking-wider block mb-1.5">
        <Smartphone size={10} className="inline mr-1" /> Instance
      </label>
      <div className="relative">
        <select value={value} onChange={(e) => onChange(e.target.value)}
          className="w-full bg-bg-input border border-border text-cyber-green px-2 py-1.5 text-xs font-mono focus:outline-none focus:border-cyber-green/50 appearance-none cursor-pointer">
          <option value="">Select instance</option>
          {instances.map((inst) => <option key={inst.instanceId} value={inst.instanceId}>{inst.instanceId} {inst.phoneNumber ? `(${formatPhoneDisplay(inst.phoneNumber)})` : ""}</option>)}
        </select>
        <ChevronDown size={12} className="absolute right-2 top-1/2 -translate-y-1/2 text-cyber-green-muted pointer-events-none" />
      </div>
    </Card>
  )
}

function SenderPhone({ value, onChange }: { value: string; onChange: (phone: string) => void }) {
  return (
    <Card className="p-3">
      <label className="text-[10px] text-cyber-green-dim uppercase tracking-wider block mb-1.5">
        <Phone size={10} className="inline mr-1" /> Sender Phone Number
      </label>
      <PhoneInput size="sm" value={value} onChange={onChange} />
    </Card>
  )
}

function CurrentRecipient({ recipient, onClear }: { recipient: Recipient; onClear: () => void }) {
  return (
    <Card className="p-3 border-cyber-green/20">
      <div className="flex items-center justify-between">
        <div>
          <p className="text-xs text-cyber-green font-bold">{recipient.name || recipient.address}</p>
          <p className="text-[10px] text-cyber-green-muted">{recipient.isGroup ? "Group" : "Contact"}</p>
        </div>
        <button onClick={onClear} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer" title="Clear the recipient"><X size={12} /></button>
      </div>
    </Card>
  )
}

interface ListProps {
  activeAddress: string
  unread: Unread
  onSelect: SelectChat
}

function ContactRow({ contact, activeAddress, unread, onSelect }: ListProps & { contact: Contact }) {
  const address = contact.phoneNumber ? storedPhoneToInput(contact.phoneNumber) : contact.jid
  const name = contact.name || contact.phoneNumber
  return (
    <button onClick={() => onSelect(address, name, false)} className={rowClass(activeAddress === address)}>
      <UserIcon size={12} className="text-cyber-green-muted shrink-0" />
      <div className="min-w-0">
        <p className="text-cyber-green truncate">{name}</p>
        <p className="text-[10px] text-cyber-green-muted" title={contact.phoneNumber}>{formatPhoneDisplay(contact.phoneNumber)}</p>
      </div>
      <UnreadBadge count={unread[chatKey(address)]} />
    </button>
  )
}

function ContactRows({ directory, ...list }: ListProps & { directory: Directory }) {
  if (directory.contactsLoading) return <p className="text-cyber-green-muted text-xs p-2">Loading...</p>
  if (directory.contacts.length === 0) return <p className="text-cyber-green-muted text-xs p-2">No contacts found</p>
  return directory.contacts.filter((c) => !c.isGroup).map((c) => <ContactRow key={c.jid} contact={c} {...list} />)
}

function ContactsTab({ directory, ...list }: ListProps & { directory: Directory }) {
  return (
    <div className="flex-1 overflow-y-auto">
      <div className="relative mb-2">
        <Search size={12} className="absolute left-2 top-1/2 -translate-y-1/2 text-cyber-green-muted" />
        <input value={directory.contactSearch} onChange={(e) => directory.setContactSearch(e.target.value)}
          placeholder="Search contacts..." className="w-full bg-bg-input border border-border text-cyber-green pl-7 pr-2 py-1.5 text-xs font-mono focus:outline-none focus:border-cyber-green/50" />
      </div>
      <ContactRows directory={directory} {...list} />
    </div>
  )
}

function GroupsTab({ directory, activeAddress, unread, onSelect }: ListProps & { directory: Directory }) {
  return (
    <div className="flex-1 overflow-y-auto">
      {directory.groups.length === 0 ? <p className="text-cyber-green-muted text-xs p-2">{directory.groupsLoading ? "Loading..." : "No groups found"}</p> :
        directory.groups.map((g) => (
          <button key={g.jid} onClick={() => onSelect(g.jid, g.name, true)} className={rowClass(activeAddress === g.jid)}>
            <UsersIcon size={12} className="text-cyber-green-muted shrink-0" />
            <div className="min-w-0">
              <p className="text-cyber-green truncate">{g.name}</p>
              <p className="text-[10px] text-cyber-green-muted">{g.participants} members</p>
            </div>
            <UnreadBadge count={unread[g.jid]} />
          </button>
        ))}
    </div>
  )
}

function CheckTab({ numberCheck, onSelect }: { numberCheck: NumberCheck; onSelect: SelectChat }) {
  const { phone, changePhone, result, checking, error, check } = numberCheck
  return (
    <div className="space-y-2 p-1">
      <div className="flex gap-1.5 items-start">
        <PhoneInput size="sm" className="flex-1 min-w-0" value={phone} error={error} onChange={changePhone} />
        <Button size="sm" onClick={check} loading={checking} disabled={!phone} title="Check the number"><CheckCircle size={12} /></Button>
      </div>
      {result && (
        <Card className={`p-2 ${result.isRegistered ? "border-cyber-green/30" : "border-cyber-danger/30"}`}>
          <Badge variant={result.isRegistered ? "success" : "danger"}>{result.isRegistered ? "Registered" : "Not Found"}</Badge>
          {result.isRegistered && (
            <div className="mt-1.5">
              <p className="text-[10px] text-cyber-green-muted">{result.jid}</p>
              <Button size="sm" variant="ghost" className="mt-1" onClick={() => onSelect(phone, phone, false)}>
                <Send size={10} className="mr-1" /> Message
              </Button>
            </div>
          )}
        </Card>
      )}
    </div>
  )
}

function ManualTab({ recipient, onChange }: { recipient: Recipient; onChange: (recipient: Recipient) => void }) {
  const setAddress = (address: string) => onChange({ ...recipient, address, name: "" })
  return (
    <Card className="p-3 space-y-2">
      <label className="text-[10px] text-cyber-green-dim uppercase tracking-wider block">Recipient</label>
      {/* A group JID is not a phone number, so it keeps the raw input. */}
      {recipient.isGroup ? (
        <input value={recipient.address} onChange={(e) => setAddress(e.target.value)}
          placeholder="120363xxxxxxxxxxxx@g.us"
          className="w-full bg-bg-input border border-border text-cyber-green px-2 py-1.5 text-xs font-mono focus:outline-none focus:border-cyber-green/50" />
      ) : (
        <PhoneInput size="sm" value={recipient.address} onChange={setAddress} />
      )}
      <label className="flex items-center gap-2 text-[10px] text-cyber-green cursor-pointer">
        <input type="checkbox" checked={recipient.isGroup} onChange={(e) => onChange({ address: "", name: "", isGroup: e.target.checked })} className="accent-cyber-green" />
        Group Message
      </label>
    </Card>
  )
}

function StatusLine({ sender, wsConnected, messageCount }: { sender: Sender; wsConnected: boolean; messageCount: number }) {
  if (sender.mode === "phone") {
    return sender.phone ? <p className="text-[10px] text-cyber-green-muted px-1">Sending via phone: {sender.phone}</p> : null
  }
  const idleText = sender.instanceId ? "Connecting..." : "Idle"
  return (
    <div className="flex items-center gap-2 px-1">
      <span className={`w-1.5 h-1.5 rounded-full ${wsConnected ? "bg-cyber-green animate-pulse" : "bg-cyber-green-muted"}`} />
      <span className="text-[10px] text-cyber-green-muted">{wsConnected ? "Live" : idleText}</span>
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
  tab: LeftTab
  onTab: (tab: LeftTab) => void
  directory: Directory
  unread: Unread
  wsConnected: boolean
  messageCount: number
}

function InstanceTabs({ sender, recipient, onSelect, tab, onTab, directory, unread, numberCheck }: SidePanelProps & { numberCheck: NumberCheck }) {
  if (!sender.instanceId) return null
  const list = { activeAddress: recipient.address, unread, onSelect }
  return (
    <>
      <div className="flex border-b border-border">
        <button onClick={() => onTab("contacts")} className={tabClass(tab === "contacts")}><UserIcon size={10} className="inline mr-0.5" /> Contacts</button>
        <button onClick={() => onTab("groups")} className={tabClass(tab === "groups")}><UsersIcon size={10} className="inline mr-0.5" /> Groups</button>
        <button onClick={() => onTab("check")} className={tabClass(tab === "check")}><CheckCircle size={10} className="inline mr-0.5" /> Check</button>
      </div>
      {tab === "contacts" && <ContactsTab directory={directory} {...list} />}
      {tab === "groups" && <GroupsTab directory={directory} {...list} />}
      {tab === "check" && <CheckTab numberCheck={numberCheck} onSelect={onSelect} />}
    </>
  )
}

function PhoneTabs({ sender, recipient, onRecipient, onSelect, tab, onTab, directory, unread }: SidePanelProps) {
  if (!sender.phone) return null
  return (
    <>
      <div className="flex border-b border-border">
        <button onClick={() => onTab("groups")} className={tabClass(tab === "groups")}><UsersIcon size={10} className="inline mr-0.5" /> Groups</button>
        <button onClick={() => onTab("manual")} className={tabClass(tab === "manual")}><UserIcon size={10} className="inline mr-0.5" /> Manual</button>
      </div>
      {tab === "groups" && <GroupsTab directory={directory} activeAddress={recipient.address} unread={unread} onSelect={onSelect} />}
      {tab === "manual" && <ManualTab recipient={recipient} onChange={onRecipient} />}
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
    <div className="w-72 shrink-0 flex flex-col gap-3">
      <h2 className="text-xl font-bold text-cyber-green">Messages</h2>

      {/* Send Mode Toggle */}
      <div className="flex border border-border">
        <button onClick={() => props.onModeSwitch("instance")} className={modeClass(byInstance)}>
          <Smartphone size={10} /> By Instance
        </button>
        <button onClick={() => props.onModeSwitch("phone")} className={modeClass(!byInstance)}>
          <Phone size={10} /> By Phone
        </button>
      </div>

      {byInstance
        ? <InstanceSelect instances={props.instances} value={sender.instanceId} onChange={props.onInstance} />
        : <SenderPhone value={sender.phone} onChange={props.onSenderPhone} />}

      {recipient.address && <CurrentRecipient recipient={recipient} onClear={() => props.onRecipient({ address: "", name: "", isGroup: false })} />}

      {byInstance ? <InstanceTabs {...props} numberCheck={numberCheck} /> : <PhoneTabs {...props} />}

      <div className="mt-auto">
        <StatusLine sender={sender} wsConnected={props.wsConnected} messageCount={props.messageCount} />
      </div>
    </div>
  )
}
