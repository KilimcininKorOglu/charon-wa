import { useState } from "react"
import { Card } from "../../components/ui/Card"
import { DetailPanel, MasterDetail } from "../../components/ui/DetailPanel"
import { IconButton } from "../../components/ui/IconButton"
import { ListNotice } from "../../components/ui/ListNotice"
import { PageHeader } from "../../components/ui/PageHeader"
import { RefreshButton } from "../../components/ui/RefreshButton"
import {
  Folder,
  FileImage,
  File as FileIcon,
  Trash2,
  ChevronRight,
  Home,
  ExternalLink,
} from "lucide-react"
import api from "../../lib/api"
import { apiFailure } from "../../lib/apiError"
import { confirmAction } from "../../lib/confirm"
import type { FileEntry } from "../../lib/types"
import { useAnswer } from "../../lib/useAnswer"
import { useAuthStore } from "../../stores/authStore"
import toast from "react-hot-toast"

function formatSize(bytes?: number): string {
  if (!bytes) return "--"
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function EntryIcon({ entry }: { entry: FileEntry }) {
  if (entry.isDir) return <Folder size={16} className="text-cyber-green-dim shrink-0" />
  if (/\.(jpg|jpeg|png|webp|gif|svg)$/i.test(entry.name)) return <FileImage size={16} className="shrink-0" />
  return <FileIcon size={16} className="text-cyber-green-muted shrink-0" />
}

const crumbClass = "text-cyber-green hover:underline cursor-pointer flex items-center gap-1 min-h-6 pointer-coarse:min-h-11 break-all text-left"

function Breadcrumb({ path, onOpen }: { path: string; onOpen: (path: string) => void }) {
  const parts = path ? path.split("/") : []
  return (
    <nav aria-label="Directory" className="flex flex-wrap items-center gap-1 text-xs mb-4">
      <button type="button" onClick={() => onOpen("")} className={crumbClass}><Home size={12} /> uploads</button>
      {parts.map((part, i) => (
        <span key={i} className="flex items-center gap-1">
          <ChevronRight size={12} className="text-cyber-green-muted shrink-0" />
          <button type="button" onClick={() => onOpen(parts.slice(0, i + 1).join("/"))} className={crumbClass}>{part}</button>
        </span>
      ))}
    </nav>
  )
}

interface FileTableProps {
  files: FileEntry[]
  onOpen: (entry: FileEntry) => void
  /** Missing when the user may not delete files. */
  onDelete?: (entry: FileEntry) => void
}

function FileTable({ files, onOpen, onDelete }: FileTableProps) {
  return (
    <Card padding="none">
      <table className="w-full text-sm">
        <thead>
          <tr className="border-b border-border text-xs text-cyber-green-muted uppercase">
            <th className="text-left px-3 py-2.5">Name</th>
            <th className="text-right px-3 py-2.5 max-sm:hidden">Size</th>
            <th className="text-right px-3 py-2.5 max-md:hidden">Modified</th>
            <th className="text-right px-3 py-2.5">Actions</th>
          </tr>
        </thead>
        <tbody>
          {files.map((entry) => (
            <tr key={entry.path} className="border-b border-border last:border-0 hover:bg-bg-hover transition-colors">
              <td className="px-3 py-1.5 w-full max-w-0">
                <button type="button" onClick={() => onOpen(entry)} title={entry.name} className="flex items-center gap-2 max-w-full min-h-7 pointer-coarse:min-h-11 text-cyber-green hover:underline cursor-pointer">
                  <EntryIcon entry={entry} />
                  <span className="truncate">{entry.name}</span>
                </button>
              </td>
              <td className="text-right px-3 py-1.5 text-cyber-green-muted text-xs whitespace-nowrap max-sm:hidden">{entry.isDir ? "--" : formatSize(entry.size)}</td>
              <td className="text-right px-3 py-1.5 text-cyber-green-muted text-xs whitespace-nowrap max-md:hidden">{new Date(entry.modTime).toLocaleString()}</td>
              <td className="px-3 py-1.5">
                {!entry.isDir && (
                  <div className="flex justify-end gap-1">
                    <a href={`/uploads/${entry.path}`} target="_blank" rel="noopener noreferrer" title="Open in a new tab"
                      className="inline-flex items-center justify-center w-7 h-7 pointer-coarse:w-11 pointer-coarse:h-11 text-cyber-green-muted hover:text-cyber-green">
                      <ExternalLink size={14} />
                    </a>
                    {onDelete && <IconButton tone="danger" onClick={() => onDelete(entry)} title="Delete"><Trash2 size={14} /></IconButton>}
                  </div>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  )
}

export function FilesPage() {
  const [currentPath, setCurrentPath] = useState("")
  const [preview, setPreview] = useState<FileEntry | null>(null)
  const isAdmin = useAuthStore((s) => s.user?.role === "admin")
  const { data, error, loading, reload } = useAnswer<FileEntry[]>(`/api/files?path=${encodeURIComponent(currentPath)}`, "Failed to load the files")
  const files = data ?? []

  const navigateTo = (path: string) => {
    setCurrentPath(path)
    setPreview(null)
  }

  const handleDelete = async (entry: FileEntry) => {
    if (!await confirmAction({ title: `Delete the file ${entry.name}?`, action: "Delete the file" })) return
    try {
      await api.delete("/api/files", { params: { path: entry.path } })
      toast.success("File deleted")
      setPreview((prev) => prev?.path === entry.path ? null : prev)
      reload()
    } catch (err) {
      toast.error(apiFailure(err, "Failed to delete file").message)
    }
  }

  const handleOpen = (entry: FileEntry) => {
    if (entry.isDir) navigateTo(entry.path)
    // SVG is excluded from inline preview. It executes scripts when opened as a
    // top-level document on the same origin, enabling stored XSS.
    else if (/\.(jpg|jpeg|png|webp|gif)$/i.test(entry.name)) setPreview(entry)
    else window.open(`/uploads/${entry.path}`, "_blank")
  }

  return (
    <MasterDetail panel={preview && (
      <DetailPanel key={preview.path} title={preview.name} onClose={() => setPreview(null)}>
        <img src={`/uploads/${preview.path}`} alt={preview.name} className="w-full border border-border bg-bg-hover"
          onError={() => { toast.error("The picture could not be loaded"); setPreview(null) }} />
      </DetailPanel>
    )}>
      <PageHeader title="File Manager"><RefreshButton onRefresh={reload} /></PageHeader>
      <Breadcrumb path={currentPath} onOpen={navigateTo} />
      {files.length === 0
        ? <ListNotice loading={loading} error={error} onRetry={reload} text="Empty directory" />
        : <FileTable files={files} onOpen={handleOpen} onDelete={isAdmin ? handleDelete : undefined} />}
    </MasterDetail>
  )
}
