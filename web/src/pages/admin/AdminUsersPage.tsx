import { useState } from "react"
import { Card } from "../../components/ui/Card"
import { Button } from "../../components/ui/Button"
import { Badge } from "../../components/ui/Badge"
import { MasterDetail } from "../../components/ui/DetailPanel"
import { Input } from "../../components/ui/Input"
import { ListNotice } from "../../components/ui/ListNotice"
import { PageHeader } from "../../components/ui/PageHeader"
import { Pagination } from "../../components/ui/Pagination"
import { RowButton } from "../../components/ui/RowButton"
import { Users, Trash2, Shield, ShieldOff } from "lucide-react"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import { confirmAction } from "../../lib/confirm"
import type { PaginatedUsers, User } from "../../lib/types"
import { useAnswer, useSettled } from "../../lib/useAnswer"
import toast from "react-hot-toast"
import { UserDetail } from "./UserDetail"

const limit = 15

interface UserTableProps {
  users: User[]
  selectedId: number
  onSelect: (user: User) => void
  onToggle: (user: User) => void
  onDelete: (user: User) => void
}

function UserTable({ users, selectedId, onSelect, onToggle, onDelete }: UserTableProps) {
  return (
    <Card padding="none">
      <table className="w-full text-sm">
        <thead>
          <tr className="border-b border-border text-xs text-cyber-green-muted uppercase">
            <th className="text-left px-3 py-2.5">User</th>
            <th className="text-left px-3 py-2.5 max-sm:hidden">Role</th>
            <th className="text-left px-3 py-2.5">Status</th>
            <th className="text-right px-3 py-2.5">Actions</th>
          </tr>
        </thead>
        <tbody>
          {users.map((user) => (
            <tr key={user.id} onClick={() => onSelect(user)}
              className={`border-b border-border last:border-0 hover:bg-bg-hover cursor-pointer transition-colors ${selectedId === user.id ? "bg-cyber-green/5" : ""}`}>
              <td className="px-3 py-2.5 w-full max-w-0">
                <RowButton expanded={selectedId === user.id} className="font-bold text-xs truncate">{user.username}</RowButton>
                <p className="text-cyber-green-muted text-xs truncate" title={user.email}>{user.email}</p>
              </td>
              <td className="px-3 py-2.5 max-sm:hidden">
                <Badge variant={user.role === "admin" ? "success" : "muted"}>{user.role}</Badge>
              </td>
              <td className="px-3 py-2.5">
                <Badge variant={user.is_active ? "success" : "danger"}>{user.is_active ? "Active" : "Inactive"}</Badge>
              </td>
              <td className="px-3 py-2.5">
                <div className="flex justify-end gap-1" onClick={(e) => e.stopPropagation()}>
                  <Button variant="ghost" size="sm" onClick={() => onToggle(user)} title={user.is_active ? "Deactivate" : "Activate"}>
                    {user.is_active ? <ShieldOff size={14} /> : <Shield size={14} />}
                  </Button>
                  <Button variant="danger" size="sm" onClick={() => onDelete(user)} title="Delete"><Trash2 size={14} /></Button>
                </div>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  )
}

export function AdminUsersPage() {
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState("")
  const settledSearch = useSettled(search)
  const [selected, setSelected] = useState<User | null>(null)

  const { data, error, loading, reload } = useAnswer<PaginatedUsers>(
    `/api/admin/users?page=${page}&limit=${limit}&search=${encodeURIComponent(settledSearch)}`, "Failed to load the users")
  const users = data?.users ?? []

  const update = async (user: User, change: Partial<User>, success: string) => {
    try {
      await api.patch(`/api/admin/users/${user.id}`, change)
      toast.success(success)
      reload()
      setSelected((prev) => prev?.id === user.id ? { ...prev, ...change } : prev)
    } catch (err) { toast.error(apiFailure(err, "Failed to update user").message) }
  }

  const handleDelete = async (user: User) => {
    if (!await confirmAction({ title: `Delete the user ${user.username} permanently?`, action: "Delete the user" })) return
    try {
      await api.delete(`/api/admin/users/${user.id}`)
      toast.success("User deleted")
      setSelected((prev) => prev?.id === user.id ? null : prev)
      reload()
    } catch (err) { toast.error(apiFailure(err, "Failed to delete user").message) }
  }

  return (
    <MasterDetail panel={selected && (
      <UserDetail key={selected.id} user={selected} onClose={() => setSelected(null)}
        onRole={(role) => update(selected, { role }, `Role changed to ${role}`)} />
    )}>
      <PageHeader title="User Management" icon={<Users size={20} />}>
        {data && <Badge variant="info">{data.total} users</Badge>}
      </PageHeader>

      <Input type="search" aria-label="Search users" placeholder="Search username, email, name..." value={search} className="mb-4"
        onChange={(e) => { setSearch(e.target.value); setPage(1) }} />

      {users.length === 0
        ? <ListNotice loading={loading} error={error} onRetry={reload} text="No users found." />
        : <UserTable users={users} selectedId={selected?.id ?? 0} onSelect={setSelected} onDelete={handleDelete}
            onToggle={(user) => update(user, { is_active: !user.is_active }, `User ${user.is_active ? "deactivated" : "activated"}`)} />}

      <Pagination page={page} limit={limit} total={data?.total} onPage={setPage} />
    </MasterDetail>
  )
}
