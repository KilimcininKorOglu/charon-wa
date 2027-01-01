import { useEffect, useState } from "react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import {
  BookUser,
  Search,
  Download,
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  Smartphone,
  Users,
  X,
  CheckCircle,
} from "lucide-react"
import { PhoneInput } from "../../components/ui/PhoneInput"
import api from "../../lib/api"
import { fetchAllInstances } from "../../lib/instances"
import { formatPhoneDisplay } from "../../lib/phone"
import type { ApiResponse, Instance, Contact } from "../../lib/types"
import { useNumberCheck } from "../messages/useNumberCheck"
import toast from "react-hot-toast"

const limit = 50

function NumberCheck({ instanceId }: { instanceId: string }) {
  const { phone, changePhone, result, checking, error, check } = useNumberCheck(instanceId)

  return (
    <Card className="mb-4">
      <div className="flex gap-2 items-end">
        <div className="flex-1">
          <label className="text-[10px] text-cyber-green-dim uppercase tracking-wider block mb-1.5"><CheckCircle size={10} className="inline mr-1" /> Number Check</label>
          <PhoneInput size="sm" value={phone} error={error} onChange={changePhone} />
        </div>
        <Button size="sm" onClick={check} loading={checking} disabled={!phone || !instanceId}>Check</Button>
      </div>
      {result && (
        <div className="mt-2">
          <Badge variant={result.isRegistered ? "success" : "danger"}>{result.isRegistered ? "Registered" : "Not Found"}</Badge>
          {result.isRegistered && <span className="text-[10px] text-cyber-green-muted ml-2">{result.jid}</span>}
        </div>
      )}
    </Card>
  )
}

interface ContactListProps {
  instanceId: string
  loading: boolean
  contacts: Contact[]
  total: number
  page: number
  selected: Contact | null
  onPage: (page: number) => void
  onSelect: (contact: Contact) => void
}

function ContactList({ instanceId, loading, contacts, total, page, selected, onPage, onSelect }: ContactListProps) {
  const totalPages = Math.ceil(total / limit)

  if (!instanceId) return <Card><p className="text-cyber-green-muted text-sm text-center py-8">Select an instance to view contacts</p></Card>
  if (loading) return <Card className="animate-pulse"><div className="h-60 bg-bg-hover rounded" /></Card>
  if (contacts.length === 0) return <Card><p className="text-cyber-green-muted text-sm text-center py-8">No contacts found</p></Card>
  return (
    <>
      <Card className="p-0 overflow-hidden">
        <table className="w-full text-xs">
          <thead>
            <tr className="border-b border-border text-cyber-green-muted uppercase">
              <th className="text-left px-3 py-2.5">Name</th>
              <th className="text-left px-3 py-2.5">Phone</th>
              <th className="text-left px-3 py-2.5">Type</th>
            </tr>
          </thead>
          <tbody>
            {contacts.map((c) => (
              <tr key={c.jid} onClick={() => onSelect(c)}
                className={`border-b border-border/50 hover:bg-bg-hover cursor-pointer transition-colors ${selected?.jid === c.jid ? "bg-cyber-green/5" : ""}`}>
                <td className="px-3 py-2 text-cyber-green">{c.name || "--"}</td>
                <td className="px-3 py-2 text-cyber-green font-mono" title={c.phoneNumber}>{formatPhoneDisplay(c.phoneNumber)}</td>
                <td className="px-3 py-2"><Badge variant={c.isGroup ? "info" : "muted"}>{c.isGroup ? "Group" : "Contact"}</Badge></td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
      {totalPages > 1 && (
        <div className="flex items-center justify-between mt-3">
          <span className="text-xs text-cyber-green-muted">Page {page} of {totalPages} ({total} contacts)</span>
          <div className="flex gap-1">
            <Button variant="ghost" size="sm" onClick={() => onPage(page - 1)} disabled={page <= 1} title="Previous page"><ChevronLeft size={14} /></Button>
            <Button variant="ghost" size="sm" onClick={() => onPage(page + 1)} disabled={page >= totalPages} title="Next page"><ChevronRight size={14} /></Button>
          </div>
        </div>
      )}
    </>
  )
}

function ContactDetail({ contact, mutualGroups, onClose }: { contact: Contact; mutualGroups: string[]; onClose: () => void }) {
  return (
    <div className="w-72 shrink-0">
      <Card>
        <div className="flex items-center justify-between mb-4">
          <h3 className="text-sm font-bold text-cyber-green-dim uppercase">Contact Detail</h3>
          <button onClick={onClose} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer" title="Close"><X size={14} /></button>
        </div>
        <div className="space-y-2 text-xs">
          <div><span className="text-cyber-green-muted">Name: </span><span className="text-cyber-green">{contact.name || "--"}</span></div>
          <div><span className="text-cyber-green-muted">Phone: </span><span className="text-cyber-green font-mono" title={contact.phoneNumber}>{formatPhoneDisplay(contact.phoneNumber)}</span></div>
          <div><span className="text-cyber-green-muted">JID: </span><span className="text-cyber-green font-mono text-[10px]">{contact.jid}</span></div>
          {contact.pushName && <div><span className="text-cyber-green-muted">Push Name: </span><span className="text-cyber-green">{contact.pushName}</span></div>}
          {contact.businessName && <div><span className="text-cyber-green-muted">Business: </span><span className="text-cyber-green">{contact.businessName}</span></div>}
          {contact.about && <div><span className="text-cyber-green-muted">About: </span><span className="text-cyber-green">{contact.about}</span></div>}
          <div><span className="text-cyber-green-muted">Type: </span><Badge variant={contact.isGroup ? "info" : "muted"}>{contact.isGroup ? "Group" : "Contact"}</Badge></div>
        </div>

        {/* Mutual Groups */}
        {mutualGroups.length > 0 && (
          <div className="mt-4 pt-4 border-t border-border">
            <h4 className="text-xs font-bold text-cyber-green-dim uppercase mb-2 flex items-center gap-1"><Users size={12} /> Mutual Groups ({mutualGroups.length})</h4>
            <div className="space-y-1">
              {mutualGroups.map((g, i) => (
                <div key={i} className="text-xs text-cyber-green bg-bg-hover px-2 py-1">{g}</div>
              ))}
            </div>
          </div>
        )}
      </Card>
    </div>
  )
}

interface ContactPage { contacts: Contact[]; total: number }

export function ContactsPage() {
  const [instances, setInstances] = useState<Instance[]>([])
  const [selectedInstance, setSelectedInstance] = useState("")
  const [answer, setAnswer] = useState<ContactPage & { address: string }>({ address: "", contacts: [], total: 0 })
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState("")

  // Detail panel
  const [selectedContact, setSelectedContact] = useState<Contact | null>(null)
  const [mutualGroups, setMutualGroups] = useState<{ address: string; names: string[] }>({ address: "", names: [] })

  useEffect(() => {
    const fetch = async () => {
      try {
        setInstances((await fetchAllInstances()).filter((i) => i.isConnected))
      } catch { /* ignore */ }
    }
    fetch()
  }, [])

  // An answer for an earlier instance, page or search is dropped, because it can arrive last.
  const address = selectedInstance && `/api/contacts/${selectedInstance}?page=${page}&limit=${limit}&search=${encodeURIComponent(search)}`
  useEffect(() => {
    if (!address) return
    let current = true
    const store = (found?: ContactPage) => {
      if (current) setAnswer({ address, contacts: found?.contacts || [], total: found?.total || 0 })
    }
    api.get<ApiResponse<ContactPage>>(address).then((res) => store(res.data.data), () => store())
    return () => { current = false }
  }, [address])

  const mutualGroupsOf = selectedContact && `/api/contacts/${selectedInstance}/${encodeURIComponent(selectedContact.jid)}/mutual-groups`
  useEffect(() => {
    if (!mutualGroupsOf) return
    let current = true
    api.get<ApiResponse<{ mutualGroups: string[]; total: number }>>(mutualGroupsOf)
      .then((res) => { if (current) setMutualGroups({ address: mutualGroupsOf, names: res.data.data?.mutualGroups || [] }) }, () => { /* no section is shown */ })
    return () => { current = false }
  }, [mutualGroupsOf])

  const handleExport = async (format: "xlsx" | "csv") => {
    if (!selectedInstance) return
    try {
      const res = await api.get(`/api/contacts/${selectedInstance}/export?format=${format}`, { responseType: "blob" })
      const url = window.URL.createObjectURL(new Blob([res.data]))
      const a = document.createElement("a")
      a.href = url
      a.download = `contacts_${selectedInstance}.${format}`
      a.click()
      window.URL.revokeObjectURL(url)
      toast.success(`Exported as ${format.toUpperCase()}`)
    } catch { toast.error("Export failed") }
  }

  return (
    <div className="flex gap-4">
      {/* Left: Contact list */}
      <div className="flex-1 min-w-0">
        <div className="flex items-center justify-between mb-6">
          <h2 className="text-xl font-bold text-cyber-green flex items-center gap-2"><BookUser size={20} /> Contacts</h2>
          {selectedInstance && (
            <div className="flex gap-2">
              <Button variant="ghost" size="sm" onClick={() => handleExport("xlsx")}><Download size={14} className="mr-1" /> XLSX</Button>
              <Button variant="ghost" size="sm" onClick={() => handleExport("csv")}><Download size={14} className="mr-1" /> CSV</Button>
            </div>
          )}
        </div>

        {/* Instance selector */}
        <Card className="mb-4">
          <div className="flex gap-3 items-end">
            <div className="flex-1">
              <label className="text-[10px] text-cyber-green-dim uppercase tracking-wider block mb-1.5"><Smartphone size={10} className="inline mr-1" /> Instance</label>
              <div className="relative">
                <select value={selectedInstance} onChange={(e) => { setSelectedInstance(e.target.value); setPage(1); setSelectedContact(null) }}
                  className="w-full bg-bg-input border border-border text-cyber-green px-3 py-2 text-xs font-mono focus:outline-none focus:border-cyber-green/50 appearance-none cursor-pointer">
                  <option value="">Select instance</option>
                  {instances.map((inst) => <option key={inst.instanceId} value={inst.instanceId}>{inst.instanceId} {inst.phoneNumber ? `(${formatPhoneDisplay(inst.phoneNumber)})` : ""}</option>)}
                </select>
                <ChevronDown size={14} className="absolute right-2 top-1/2 -translate-y-1/2 text-cyber-green-muted pointer-events-none" />
              </div>
            </div>
            <div className="flex-1">
              <label className="text-[10px] text-cyber-green-dim uppercase tracking-wider block mb-1.5"><Search size={10} className="inline mr-1" /> Search</label>
              <div className="relative">
                <Search size={14} className="absolute left-2 top-1/2 -translate-y-1/2 text-cyber-green-muted" />
                <input value={search} onChange={(e) => { setSearch(e.target.value); setPage(1) }} placeholder="Name, phone, JID..."
                  className="w-full bg-bg-input border border-border text-cyber-green pl-8 pr-3 py-2 text-xs font-mono focus:outline-none focus:border-cyber-green/50" />
              </div>
            </div>
          </div>
        </Card>

        <NumberCheck instanceId={selectedInstance} />

        <ContactList instanceId={selectedInstance} loading={answer.address !== address} contacts={answer.contacts} total={answer.total} page={page}
          selected={selectedContact} onPage={setPage} onSelect={setSelectedContact} />
      </div>

      {/* Right: Detail panel */}
      {selectedContact && <ContactDetail contact={selectedContact} mutualGroups={mutualGroups.address === mutualGroupsOf ? mutualGroups.names : []} onClose={() => setSelectedContact(null)} />}
    </div>
  )
}
