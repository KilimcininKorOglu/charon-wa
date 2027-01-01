import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import type { WarmingLog, WarmingRoom } from "../../lib/types"
import { selectClass } from "./forms"
import { FieldLabel, ListNotice, SidePanel } from "./shared"
import type { Logs } from "./useLogs"

function LogFilters({ logs, rooms }: { logs: Logs; rooms: WarmingRoom[] }) {
  return (
    <div className="flex gap-3 mb-4 items-end">
      <div className="flex-1">
        <FieldLabel>Room</FieldLabel>
        <select value={logs.roomId} onChange={(e) => logs.setRoomId(e.target.value)} className={selectClass}>
          <option value="">Select room</option>
          {rooms.map(r => <option key={r.id} value={r.id}>{r.name} ({r.status})</option>)}
        </select>
      </div>
      <div>
        <FieldLabel>Status</FieldLabel>
        <div className="flex gap-1">
          {["", "SUCCESS", "FAILED"].map(s => (
            <button key={s} onClick={() => logs.setStatus(s)}
              className={`px-2 py-1.5 text-xs font-mono border cursor-pointer transition-all ${logs.status === s ? "border-cyber-green bg-cyber-green/10 text-cyber-green" : "border-border text-cyber-green-muted hover:border-cyber-green/30"}`}>
              {s || "ALL"}
            </button>
          ))}
        </div>
      </div>
      <Button onClick={logs.fetchLogs} disabled={!logs.roomId}>Load</Button>
    </div>
  )
}

function LogTable({ logs }: { logs: Logs }) {
  if (logs.loading || logs.error || logs.logs.length === 0) return <ListNotice loading={logs.loading} error={logs.error} onRetry={logs.fetchLogs} text={logs.roomId ? "No logs found." : "Select a room."} />
  return (
    <Card className="p-0 overflow-hidden">
      <table className="w-full text-xs">
        <thead><tr className="border-b border-border text-cyber-green-muted uppercase">
          <th className="text-left px-3 py-2">Status</th><th className="text-left px-3 py-2">Message</th><th className="text-right px-3 py-2">Time</th>
        </tr></thead>
        <tbody>{logs.logs.map(log => (
          <tr key={log.id} className={`border-b border-border/50 hover:bg-bg-hover cursor-pointer ${logs.selectedLog?.id === log.id ? "bg-cyber-green/5" : ""}`} onClick={() => logs.selectLog(log)}>
            <td className="px-3 py-2"><Badge variant={log.status === "SUCCESS" ? "success" : "danger"}>{log.status}</Badge></td>
            <td className="px-3 py-2 text-cyber-green-muted max-w-md truncate">{log.messageContent}</td>
            <td className="px-3 py-2 text-right text-cyber-green-muted">{new Date(log.executedAt).toLocaleString()}</td>
          </tr>
        ))}</tbody>
      </table>
    </Card>
  )
}

function LogDetail({ log }: { log: WarmingLog }) {
  return (
    <div className="space-y-3 text-xs">
      <div>
        <span className="text-cyber-green-muted">Status: </span>
        <Badge variant={log.status === "SUCCESS" ? "success" : "danger"}>{log.status}</Badge>
      </div>
      <div>
        <span className="text-cyber-green-dim uppercase tracking-wider block mb-1">Message</span>
        <p className="text-cyber-green whitespace-pre-wrap break-words bg-bg-hover p-2 border border-border">{log.messageContent}</p>
      </div>
      <div>
        <span className="text-cyber-green-muted">Room: </span>
        <span className="text-cyber-green font-mono text-[10px]">{log.roomId}</span>
      </div>
      <div>
        <span className="text-cyber-green-muted">Sender: </span>
        <span className="text-cyber-green font-mono text-[10px]">{log.senderInstanceId}</span>
      </div>
      {log.receiverInstanceId && (
        <div>
          <span className="text-cyber-green-muted">Receiver: </span>
          <span className="text-cyber-green font-mono text-[10px]">{log.receiverInstanceId}</span>
        </div>
      )}
      {log.scriptLineId && (
        <div>
          <span className="text-cyber-green-muted">Script Line: </span>
          <span className="text-cyber-green">#{log.scriptLineId}</span>
        </div>
      )}
      {log.errorMessage && (
        <div>
          <span className="text-cyber-green-dim uppercase tracking-wider block mb-1">Error</span>
          <p className="text-cyber-danger text-[10px] bg-cyber-danger/5 p-2 border border-cyber-danger/20">{log.errorMessage}</p>
        </div>
      )}
      <div>
        <span className="text-cyber-green-muted">Time: </span>
        <span className="text-cyber-green">{new Date(log.executedAt).toLocaleString()}</span>
      </div>
    </div>
  )
}

export function LogsTab({ logs, rooms }: { logs: Logs; rooms: WarmingRoom[] }) {
  return (
    <div className="flex gap-4">
      <div className="flex-1 min-w-0">
        <LogFilters logs={logs} rooms={rooms} />
        <LogTable logs={logs} />
      </div>
      {logs.selectedLog && (
        <SidePanel title="Log Detail" onClose={logs.closeLog}>
          {logs.loadingDetail ? <p className="text-cyber-green-muted text-xs">Loading...</p> : logs.detail && <LogDetail log={logs.detail} />}
        </SidePanel>
      )}
    </div>
  )
}
