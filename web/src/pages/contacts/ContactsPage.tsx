import { useState } from "react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { DetailPanel, MasterDetail } from "../../components/ui/DetailPanel"
import { Input } from "../../components/ui/Input"
import { InstanceSelect } from "../../components/ui/InstanceSelect"
import { ListNotice } from "../../components/ui/ListNotice"
import { LoadError } from "../../components/ui/LoadError"
import { PageHeader } from "../../components/ui/PageHeader"
import { Pagination } from "../../components/ui/Pagination"
import { PhoneInput } from "../../components/ui/PhoneInput"
import { RowButton } from "../../components/ui/RowButton"
import { BookUser, Download, Users } from "lucide-react"
import api from "../../lib/api"
import { formatPhoneDisplay } from "../../lib/phone"
import type { Contact } from "../../lib/types"
import { useAnswer, useSettled } from "../../lib/useAnswer"
import { useConnectedInstances } from "../../lib/useConnectedInstances"
import { useNumberCheck } from "../messages/useNumberCheck"
import toast from "react-hot-toast"

const limit = 50

function NumberCheck({ instanceId }: { instanceId: string }) {
  const { phone, changePhone, result, checking, error, check } = useNumberCheck(instanceId)

  return (
    <Card className="mb-4">
      <div className="flex flex-wrap gap-2 items-end">
        <PhoneInput label="Number Check" size="sm" value={phone} error={error} onChange={changePhone} className="flex-1 basis-64" />
        <Button size="sm" onClick={check} loading={checking} disabled={!phone || !instanceId}>Check</Button>
      </div>
      {result && (
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <Badge variant={result.isRegistered ? "success" : "danger"}>{result.isRegistered ? "Registered" : "Not Found"}</Badge>
          {result.isRegistered && <span className="text-xs text-cyber-green-muted break-all">{result.jid}</span>}
        </div>
      )}
    </Card>
  )
}

interface ContactTableProps {
  contacts: Contact[]
  selected: Contact | null
  onSelect: (contact: Contact) => void
}

function ContactTable({ contacts, selected, onSelect }: ContactTableProps) {
  return (
    <Card padding="none">
      <table className="w-full text-xs">
        <thead>
          <tr className="border-b border-border text-cyber-green-muted uppercase">
            <th className="text-left px-3 py-2.5">Name</th>
            <th className="text-left px-3 py-2.5">Phone</th>
            <th className="text-left px-3 py-2.5 max-sm:hidden">Type</th>
          </tr>
        </thead>
        <tbody>
          {contacts.map((c) => (
            <tr key={c.jid} onClick={() => onSelect(c)}
              className={`border-b border-border last:border-0 hover:bg-bg-hover cursor-pointer transition-colors ${selected?.jid === c.jid ? "bg-cyber-green/5" : ""}`}>
              <td className="px-3 py-2 w-full max-w-0"><RowButton expanded={selected?.jid === c.jid} className="truncate">{c.name || c.pushName || c.jid}</RowButton></td>
              <td className="px-3 py-2 text-cyber-green whitespace-nowrap" title={c.phoneNumber}>{formatPhoneDisplay(c.phoneNumber)}</td>
              <td className="px-3 py-2 max-sm:hidden"><Badge variant={c.isGroup ? "info" : "muted"}>{c.isGroup ? "Group" : "Contact"}</Badge></td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  )
}

function Detail({ label, value }: { label: string; value?: string }) {
  if (!value) return null
  return <div><span className="text-cyber-green-muted">{label}: </span><span className="text-cyber-green break-words">{value}</span></div>
}

function ContactDetail({ instanceId, contact, onClose }: { instanceId: string; contact: Contact; onClose: () => void }) {
  const { data, error, reload } = useAnswer<{ mutualGroups: string[] }>(
    `/api/contacts/${instanceId}/${encodeURIComponent(contact.jid)}/mutual-groups`, "Failed to load the mutual groups")
  const mutualGroups = data?.mutualGroups ?? []
  return (
    <DetailPanel title="Contact Detail" onClose={onClose}>
      <div className="space-y-2 text-xs">
        <Detail label="Name" value={contact.name || "--"} />
        <Detail label="Phone" value={formatPhoneDisplay(contact.phoneNumber)} />
        <Detail label="JID" value={contact.jid} />
        <Detail label="Push Name" value={contact.pushName} />
        <Detail label="Business" value={contact.businessName} />
        <Detail label="About" value={contact.about} />
        <Detail label="Type" value={contact.isGroup ? "Group" : "Contact"} />
      </div>

      {error && <LoadError message={error} onRetry={reload} />}
      {mutualGroups.length > 0 && (
        <div className="mt-4 pt-4 border-t border-border">
          <h3 className="text-xs font-bold text-cyber-green-dim uppercase mb-2 flex items-center gap-1"><Users size={12} /> Mutual Groups ({mutualGroups.length})</h3>
          <ul className="space-y-1">
            {mutualGroups.map((g, i) => (
              <li key={i} className="text-xs text-cyber-green bg-bg-hover px-2 py-1">{g}</li>
            ))}
          </ul>
        </div>
      )}
    </DetailPanel>
  )
}

interface ContactPage { contacts: Contact[]; total: number }

export function ContactsPage() {
  const instances = useConnectedInstances()
  const [instanceId, setInstanceId] = useState("")
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState("")
  const settledSearch = useSettled(search)
  const [selected, setSelected] = useState<Contact | null>(null)

  const { data, error, loading, reload } = useAnswer<ContactPage>(
    instanceId && `/api/contacts/${instanceId}?page=${page}&limit=${limit}&search=${encodeURIComponent(settledSearch)}`, "Failed to load the contacts")
  const contacts = data?.contacts ?? []

  const handleExport = async (format: "xlsx" | "csv") => {
    try {
      const res = await api.get(`/api/contacts/${instanceId}/export?format=${format}`, { responseType: "blob" })
      const url = window.URL.createObjectURL(new Blob([res.data]))
      const a = document.createElement("a")
      a.href = url
      a.download = `contacts_${instanceId}.${format}`
      a.click()
      window.URL.revokeObjectURL(url)
      toast.success(`Exported as ${format.toUpperCase()}`)
    } catch { toast.error("Export failed") }
  }

  return (
    <MasterDetail panel={selected && <ContactDetail key={selected.jid} instanceId={instanceId} contact={selected} onClose={() => setSelected(null)} />}>
      <PageHeader title="Contacts" icon={<BookUser size={20} />}>
        {instanceId && (
          <>
            <Button variant="ghost" size="sm" onClick={() => handleExport("xlsx")}><Download size={14} className="mr-1" /> XLSX</Button>
            <Button variant="ghost" size="sm" onClick={() => handleExport("csv")}><Download size={14} className="mr-1" /> CSV</Button>
          </>
        )}
      </PageHeader>

      <Card className="mb-4 grid sm:grid-cols-2 gap-3">
        <InstanceSelect label="Instance" instances={instances} value={instanceId} onChange={(id) => { setInstanceId(id); setPage(1); setSelected(null) }} />
        <Input type="search" label="Search" size="sm" value={search} placeholder="Name, phone, JID..." onChange={(e) => { setSearch(e.target.value); setPage(1) }} />
      </Card>

      <NumberCheck instanceId={instanceId} />

      {contacts.length === 0
        ? <ListNotice loading={loading} error={error} onRetry={reload} text={instanceId ? "No contacts found" : "Select an instance to view contacts"} />
        : <ContactTable contacts={contacts} selected={selected} onSelect={setSelected} />}
      <Pagination page={page} limit={limit} total={data?.total} onPage={setPage} />
    </MasterDetail>
  )
}
