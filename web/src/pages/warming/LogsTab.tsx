import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { DetailPanel, MasterDetail } from "../../components/ui/DetailPanel"
import { ListNotice } from "../../components/ui/ListNotice"
import { RowButton } from "../../components/ui/RowButton"
import { SegmentedButtons } from "../../components/ui/SegmentedButtons"
import { Select } from "../../components/ui/Select"
import type { WarmingLog, WarmingRoom } from "../../lib/types"
import { logStatuses, roomStatuses } from "./labels"
import type { Logs } from "./useLogs"

const statusOptions = [
  { value: "", label: "All" },
  { value: "SUCCESS", label: logStatuses.SUCCESS.label },
  { value: "FAILED", label: logStatuses.FAILED.label },
]

function LogStatus({ status }: { status: WarmingLog["status"] }) {
  return <Badge variant={logStatuses[status].variant}>{logStatuses[status].label}</Badge>
}

function LogFilters({ logs, rooms }: { logs: Logs; rooms: WarmingRoom[] }) {
  return (
    <div className="flex flex-wrap gap-3 mb-4 items-end">
      <Select label="Room" size="sm" value={logs.roomId} onChange={(e) => logs.setRoomId(e.target.value)} className="flex-1 basis-56">
        <option value="">Select room</option>
        {rooms.map(r => <option key={r.id} value={r.id}>{r.name} ({roomStatuses[r.status].label})</option>)}
      </Select>
      <SegmentedButtons label="Status" showLabel options={statusOptions} value={logs.status} onChange={logs.setStatus} />
      <Button size="sm" onClick={logs.fetchLogs} disabled={!logs.roomId}>Load</Button>
    </div>
  )
}

function LogTable({ logs }: { logs: Logs }) {
  if (logs.loading || logs.error || logs.logs.length === 0) return <ListNotice loading={logs.loading} error={logs.error} onRetry={logs.fetchLogs} text={logs.roomId ? "No logs found." : "Select a room."} />
  return (
    <Card padding="none">
      <table className="w-full text-xs">
        <thead><tr className="border-b border-border text-cyber-green-muted uppercase">
          <th className="text-left px-3 py-2">Status</th><th className="text-left px-3 py-2">Message</th><th className="text-right px-3 py-2 max-sm:hidden">Time</th>
        </tr></thead>
        <tbody>{logs.logs.map(log => (
          <tr key={log.id} className={`border-b border-border last:border-0 hover:bg-bg-hover cursor-pointer ${logs.selectedLog?.id === log.id ? "bg-cyber-green/5" : ""}`} onClick={() => logs.selectLog(log)}>
            <td className="px-3 py-2"><LogStatus status={log.status} /></td>
            <td className="px-3 py-2 w-full max-w-0"><RowButton expanded={logs.selectedLog?.id === log.id} className="truncate">{log.messageContent}</RowButton></td>
            <td className="px-3 py-2 text-right text-cyber-green-muted whitespace-nowrap max-sm:hidden">{new Date(log.executedAt).toLocaleString()}</td>
          </tr>
        ))}</tbody>
      </table>
    </Card>
  )
}

function Detail({ label, value }: { label: string; value?: string }) {
  if (!value) return null
  return <div><span className="text-cyber-green-muted">{label}: </span><span className="text-cyber-green break-all">{value}</span></div>
}

function LogDetail({ log }: { log: WarmingLog }) {
  return (
    <div className="space-y-3 text-xs">
      <div><span className="text-cyber-green-muted">Status: </span><LogStatus status={log.status} /></div>
      <div>
        <h3 className="text-cyber-green-dim uppercase tracking-wider mb-1">Message</h3>
        <p className="text-cyber-green whitespace-pre-wrap break-words bg-bg-hover p-2">{log.messageContent}</p>
      </div>
      <Detail label="Room" value={log.roomId} />
      <Detail label="Sender" value={log.senderInstanceId} />
      <Detail label="Receiver" value={log.receiverInstanceId} />
      <Detail label="Script Line" value={log.scriptLineId ? `#${log.scriptLineId}` : ""} />
      {log.errorMessage && (
        <div>
          <h3 className="text-cyber-green-dim uppercase tracking-wider mb-1">Error</h3>
          <p className="text-cyber-danger break-words bg-cyber-danger/5 p-2">{log.errorMessage}</p>
        </div>
      )}
      <Detail label="Time" value={new Date(log.executedAt).toLocaleString()} />
    </div>
  )
}

export function LogsTab({ logs, rooms }: { logs: Logs; rooms: WarmingRoom[] }) {
  return (
    <MasterDetail panel={logs.selectedLog && (
      <DetailPanel key={logs.selectedLog.id} title="Log Detail" onClose={logs.closeLog}>
        {logs.loadingDetail ? <p className="text-cyber-green-muted text-xs">Loading...</p> : logs.detail && <LogDetail log={logs.detail} />}
      </DetailPanel>
    )}>
      <LogFilters logs={logs} rooms={rooms} />
      <LogTable logs={logs} />
    </MasterDetail>
  )
}
