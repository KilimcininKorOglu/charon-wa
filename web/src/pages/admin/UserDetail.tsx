import { useState } from "react"
import { Link2, Unlink } from "lucide-react"
import toast from "react-hot-toast"
import { Button } from "../../components/ui/Button"
import { DetailPanel } from "../../components/ui/DetailPanel"
import { IconButton } from "../../components/ui/IconButton"
import { Input } from "../../components/ui/Input"
import { LoadError } from "../../components/ui/LoadError"
import { Select } from "../../components/ui/Select"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import type { User } from "../../lib/types"
import { useAnswer } from "../../lib/useAnswer"

interface UserInstanceAssignment {
  instanceId: string
  permissionLevel: string
  createdAt: string
}

function InstanceAccess({ userId }: { userId: number }) {
  const address = `/api/admin/users/${userId}/instances`
  const { data, error, loading, reload } = useAnswer<UserInstanceAssignment[]>(address, "Failed to load the instances of the user")
  const [instanceId, setInstanceId] = useState("")

  const assign = async () => {
    try {
      await api.post(address, { instanceId })
      toast.success("Instance assigned")
      setInstanceId("")
      reload()
    } catch (err) { toast.error(apiFailure(err, "Failed to assign instance").message) }
  }

  const revoke = async (id: string) => {
    try {
      await api.delete(`${address}/${id}`)
      toast.success("Instance revoked")
      reload()
    } catch (err) { toast.error(apiFailure(err, "Failed to revoke instance").message) }
  }

  return (
    <div className="mt-6 border-t border-border pt-4 space-y-3">
      <h3 className="text-xs font-bold text-cyber-green-dim uppercase flex items-center gap-1.5"><Link2 size={12} /> Instance Access</h3>
      <div className="flex gap-1.5 items-end">
        <Input label="Instance ID" size="sm" value={instanceId} onChange={(e) => setInstanceId(e.target.value)} className="flex-1" />
        <Button size="sm" onClick={assign} disabled={!instanceId}>Assign</Button>
      </div>
      {error && <LoadError message={error} onRetry={reload} />}
      {!loading && !error && !data?.length && <p className="text-cyber-green-muted text-xs">No instances assigned</p>}
      <div className="space-y-1">
        {data?.map((inst) => (
          <div key={inst.instanceId} className="flex items-center justify-between gap-2 bg-bg-hover pl-2 text-xs">
            <span className="text-cyber-green break-all">{inst.instanceId}</span>
            <IconButton tone="danger" onClick={() => revoke(inst.instanceId)} title="Remove the access"><Unlink size={14} /></IconButton>
          </div>
        ))}
      </div>
    </div>
  )
}

interface UserDetailProps {
  user: User
  onRole: (role: string) => void
  onClose: () => void
}

/** Shows one user, with the role and the instances that the user may use. */
export function UserDetail({ user, onRole, onClose }: UserDetailProps) {
  return (
    <DetailPanel title="User Detail" onClose={onClose}>
      <div className="space-y-3 text-xs">
        <div><span className="text-cyber-green-muted">Username: </span><span className="text-cyber-green break-all">{user.username}</span></div>
        <div><span className="text-cyber-green-muted">Email: </span><span className="text-cyber-green break-all">{user.email}</span></div>
        <div><span className="text-cyber-green-muted">Full Name: </span><span className="text-cyber-green">{user.full_name || "--"}</span></div>
        <div><span className="text-cyber-green-muted">Created: </span><span className="text-cyber-green">{new Date(user.created_at).toLocaleDateString()}</span></div>
        <Select label="Role" size="sm" value={user.role} onChange={(e) => onRole(e.target.value)}>
          <option value="user">user</option>
          <option value="admin">admin</option>
          <option value="viewer">viewer</option>
        </Select>
      </div>
      <InstanceAccess userId={user.id} />
    </DetailPanel>
  )
}
