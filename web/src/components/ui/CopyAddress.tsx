import { Copy } from "lucide-react"
import toast from "react-hot-toast"

/** Shows an address that the user enters in another application. */
export function CopyAddress({ label, url }: { label: string; url: string }) {
  const copy = async () => {
    try {
      // Over plain HTTP the browser has no navigator.clipboard, which also throws here.
      await navigator.clipboard.writeText(url)
      toast.success("Copied to clipboard")
    } catch { toast.error("The browser did not allow copying. Select the address and copy it by hand.") }
  }
  return (
    <div>
      <p className="text-xs text-cyber-green-dim uppercase tracking-wider mb-1.5">{label}</p>
      <div className="flex items-center gap-2">
        <code className="text-sm text-cyber-green select-all break-all">{url}</code>
        <button type="button" onClick={copy} className="text-cyber-green-muted hover:text-cyber-green cursor-pointer shrink-0" title={`Copy: ${label}`}>
          <Copy size={14} />
        </button>
      </div>
    </div>
  )
}
