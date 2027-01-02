import { Copy } from "lucide-react"
import toast from "react-hot-toast"
import { labelClass } from "./fieldStyles"
import { IconButton } from "./IconButton"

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
      <p className={`${labelClass} mb-1`}>{label}</p>
      <div className="flex items-center gap-2">
        <code className="text-sm text-cyber-green select-all break-all">{url}</code>
        <IconButton onClick={copy} title={`Copy: ${label}`}><Copy size={14} /></IconButton>
      </div>
    </div>
  )
}
