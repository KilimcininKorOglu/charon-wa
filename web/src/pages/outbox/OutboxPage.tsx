import { useState } from "react"
import { Card } from "../../components/ui/Card"
import { Badge } from "../../components/ui/Badge"
import { DetailPanel, MasterDetail } from "../../components/ui/DetailPanel"
import { ListNotice } from "../../components/ui/ListNotice"
import { PageHeader } from "../../components/ui/PageHeader"
import { Pagination } from "../../components/ui/Pagination"
import { RefreshButton } from "../../components/ui/RefreshButton"
import { RowButton } from "../../components/ui/RowButton"
import { SegmentedButtons } from "../../components/ui/SegmentedButtons"
import { Select } from "../../components/ui/Select"
import { Mail } from "lucide-react"
import { formatPhoneDisplay } from "../../lib/phone"
import { pageNumber, useFilters } from "../../lib/query"
import type { OutboxMessage } from "../../lib/types"
import { useAnswer } from "../../lib/useAnswer"

const limit = 25

const statuses = [
  { value: "", label: "All" },
  { value: "0", label: "Pending" },
  { value: "1", label: "Sent" },
  { value: "2", label: "Failed" },
  { value: "3", label: "Processing" },
] as const

type StatusFilter = (typeof statuses)[number]["value"]

const statusVariants = ["warning", "success", "danger", "info"] as const

function StatusBadge({ status }: { status: number }) {
  const label = statuses.find((s) => s.value === String(status))?.label ?? "Unknown"
  return <Badge variant={statusVariants[status] ?? "muted"}>{label}</Badge>
}

interface MessageTableProps {
  messages: OutboxMessage[]
  selected: OutboxMessage | null
  onSelect: (msg: OutboxMessage) => void
}

function MessageTable({ messages, selected, onSelect }: MessageTableProps) {
  return (
    <Card padding="none">
      <table className="w-full text-xs">
        <thead>
          <tr className="border-b border-border text-cyber-green-muted uppercase">
            <th className="text-left px-3 py-2 max-md:hidden">ID</th>
            <th className="text-left px-3 py-2">Destination</th>
            <th className="text-left px-3 py-2">Message</th>
            <th className="text-left px-3 py-2 max-md:hidden">App</th>
            <th className="text-left px-3 py-2">Status</th>
            <th className="text-right px-3 py-2 max-md:hidden">Time</th>
          </tr>
        </thead>
        <tbody>
          {messages.map((msg) => (
            <tr key={msg.id_outbox} onClick={() => onSelect(msg)}
              className={`border-b border-border last:border-0 cursor-pointer transition-colors ${selected?.id_outbox === msg.id_outbox ? "bg-cyber-green/5" : "hover:bg-bg-hover"}`}>
              <td className="px-3 py-2 text-cyber-green-muted max-md:hidden">#{msg.id_outbox}</td>
              <td className="px-3 py-2 whitespace-nowrap" title={msg.destination}>
                <RowButton expanded={selected?.id_outbox === msg.id_outbox}>{formatPhoneDisplay(msg.destination)}</RowButton>
              </td>
              <td className="px-3 py-2 text-cyber-green-muted w-full max-w-0 truncate">{msg.messages}</td>
              <td className="px-3 py-2 max-md:hidden">{msg.application && <Badge variant="muted">{msg.application}</Badge>}</td>
              <td className="px-3 py-2"><StatusBadge status={msg.status} /></td>
              <td className="px-3 py-2 text-right text-cyber-green-muted whitespace-nowrap max-md:hidden">{new Date(msg.insert_date_time).toLocaleString()}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  )
}

function Detail({ label, value }: { label: string; value?: string | number }) {
  if (value === undefined || value === "") return null
  return <div><span className="text-cyber-green-muted">{label}: </span><span className="text-cyber-green break-all">{value}</span></div>
}

function MessageDetail({ message, onClose }: { message: OutboxMessage; onClose: () => void }) {
  return (
    <DetailPanel title={`Message #${message.id_outbox}`} onClose={onClose}>
      <div className="space-y-3 text-xs">
        <div><span className="text-cyber-green-muted">Status: </span><StatusBadge status={message.status} /></div>
        <Detail label="Destination" value={formatPhoneDisplay(message.destination)} />
        <Detail label="From" value={message.from_number} />
        <Detail label="Application" value={message.application} />
        <Detail label="Ref ID" value={message.table_id} />
        <div>
          <h3 className="text-cyber-green-dim uppercase tracking-wider mb-1">Message</h3>
          <p className="text-cyber-green whitespace-pre-wrap break-words bg-bg-hover p-2">{message.messages}</p>
        </div>
        <Detail label="Media" value={message.file} />
        {message.msg_error && (
          <div>
            <h3 className="text-cyber-green-dim uppercase tracking-wider mb-1">Error</h3>
            <p className="text-cyber-danger break-words bg-cyber-danger/5 p-2">{message.msg_error}</p>
          </div>
        )}
        <div className="pt-2 border-t border-border space-y-1">
          <Detail label="Queued" value={new Date(message.insert_date_time).toLocaleString()} />
          {message.sending_date_time && <Detail label="Sent" value={new Date(message.sending_date_time).toLocaleString()} />}
          <Detail label="Priority" value={message.priority} />
        </div>
      </div>
    </DetailPanel>
  )
}

/** Reads the filters from the address of the page, and builds the address of the list for the API. */
function readFilters(params: URLSearchParams) {
  const page = pageNumber(params.get("page"))
  const application = params.get("application") ?? ""
  const status: StatusFilter = statuses.find((s) => s.value === params.get("status"))?.value ?? ""
  const query = new URLSearchParams({ page: String(page), limit: String(limit) })
  if (status) query.set("status", status)
  if (application) query.set("application", application)
  return { page, application, status, address: `/api/outbox/messages?${query}` }
}

function useMessages(address: string) {
  const { data, ...state } = useAnswer<{ messages: OutboxMessage[] | null; total: number }>(address, "Failed to load the messages")
  return { ...state, messages: data?.messages ?? [], total: data?.total }
}

export function OutboxPage() {
  const [params, changeFilters] = useFilters()
  const { page, application, status, address } = readFilters(params)
  const [selected, setSelected] = useState<OutboxMessage | null>(null)
  const { messages, total, error, loading, reload } = useMessages(address)
  const { data: applications, error: applicationsError } = useAnswer<string[]>("/api/blast-outbox/available-applications", "Failed to load the applications")

  return (
    <MasterDetail panel={selected && <MessageDetail key={selected.id_outbox} message={selected} onClose={() => setSelected(null)} />}>
      <PageHeader title="Outbox Queue" icon={<Mail size={20} />}>
        {total !== undefined && <span className="text-xs text-cyber-green-muted">{total} messages</span>}
        <RefreshButton onRefresh={reload} />
      </PageHeader>

      <div className="flex gap-3 mb-4 items-end flex-wrap">
        <Select label="Application" size="sm" value={application} onChange={(e) => changeFilters({ application: e.target.value, page: "" })} className="w-40">
          <option value="">All</option>
          {applications?.map((a) => <option key={a} value={a}>{a}</option>)}
        </Select>
        {applicationsError && <p role="alert" className="text-xs text-cyber-danger">{applicationsError}</p>}
        <SegmentedButtons<StatusFilter> label="Status" showLabel options={statuses} value={status} onChange={(value) => changeFilters({ status: value, page: "" })} />
      </div>

      {messages.length === 0
        ? <ListNotice loading={loading} error={error} onRetry={reload} text="No messages found." />
        : <MessageTable messages={messages} selected={selected} onSelect={setSelected} />}
      <Pagination page={page} limit={limit} total={total} onPage={(next) => changeFilters({ page: next > 1 ? String(next) : "" })} />
    </MasterDetail>
  )
}
