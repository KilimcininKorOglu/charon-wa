import { useRef } from "react"
import { NavLink } from "react-router-dom"
import toast from "react-hot-toast"
import { LogOut, Menu, X } from "lucide-react"
import { apiFailure } from "../../lib/apiError"
import { useAuthStore } from "../../stores/authStore"
import { IconButton } from "../ui/IconButton"
import { navItems, adminItems, bottomItems } from "./navItems"

const itemClass = "flex items-center gap-3 px-3 py-2 pointer-coarse:min-h-11 text-sm transition-colors duration-200 border-l-2"

const linkClass = ({ isActive }: { isActive: boolean }) =>
  `${itemClass} ${
    isActive
      ? "border-cyber-green text-cyber-green bg-cyber-green/10"
      : "border-transparent text-cyber-green-muted hover:text-cyber-green hover:border-cyber-green/30 hover:bg-bg-hover"
  }`

function NavLinks({ items }: { items: typeof navItems }) {
  return items.map((item) => (
    <NavLink key={item.to} to={item.to} end={item.to === "/"} className={linkClass}>
      <item.icon size={16} />
      {item.label}
    </NavLink>
  ))
}

function Brand() {
  return (
    <div className="flex items-center gap-3">
      <img src="/favicon.svg" alt="" className="w-9 h-9 shrink-0" />
      <div>
        <p className="text-lg/6 font-bold text-cyber-green tracking-wider">Charon</p>
        <p className="text-xs text-cyber-green-muted whitespace-nowrap">WhatsApp Automation</p>
      </div>
    </div>
  )
}

/** The links to the pages, the sign-out and the name of the user. */
function Navigation() {
  const { user, logout } = useAuthStore()

  const handleLogout = async () => {
    try {
      await logout()
    } catch (err) {
      toast.error(`You are still signed in. ${apiFailure(err, "The server did not answer, try again").message}`)
    }
  }

  return (
    <>
      <nav aria-label="Main" className="flex-1 py-3 overflow-y-auto">
        <NavLinks items={navItems} />
        {user?.role === "admin" && (
          <>
            <p className="px-3 mt-4 mb-2 text-xs text-cyber-green-muted">Admin</p>
            <NavLinks items={adminItems} />
          </>
        )}
      </nav>

      <div className="border-t border-border py-2">
        <NavLinks items={bottomItems} />
        <button type="button" onClick={handleLogout} className={`${itemClass} w-full border-transparent text-cyber-danger hover:bg-cyber-danger/5 cursor-pointer`}>
          <LogOut size={16} />
          Logout
        </button>
      </div>

      {user && (
        <div className="px-4 py-3 border-t border-border text-xs">
          <p className="text-cyber-green truncate">{user.username}</p>
          <p className="text-cyber-green-muted">{user.role}</p>
        </div>
      )}
    </>
  )
}

/** The navigation beside the page on a wide window. */
export function Sidebar() {
  return (
    <aside aria-label="Menu" className="max-lg:hidden fixed left-0 top-0 h-dvh w-56 bg-bg-secondary border-r border-border flex flex-col z-40">
      <div className="px-4 py-5 border-b border-border"><Brand /></div>
      <Navigation />
    </aside>
  )
}

/** The bar above the page on a narrow window. Its button opens the navigation. */
export function MobileNav() {
  const dialog = useRef<HTMLDialogElement>(null)

  // A click on the dialog itself is a click on its backdrop. A link opens another page.
  const closeAfterClick = (e: React.MouseEvent) => {
    if (e.target === dialog.current || (e.target as Element).closest("a")) dialog.current?.close()
  }

  return (
    <header className="lg:hidden sticky top-0 z-40 h-14 px-4 flex items-center justify-between bg-bg-secondary border-b border-border">
      <Brand />
      <IconButton title="Open the menu" onClick={() => dialog.current?.showModal()} className="w-11 h-11 -mr-2"><Menu size={20} /></IconButton>
      <dialog ref={dialog} aria-label="Menu" onClick={closeAfterClick}
        className="m-0 h-dvh max-h-none w-72 max-w-[85vw] p-0 bg-bg-secondary border-r border-border backdrop:bg-black/60">
        <div className="h-full flex flex-col">
          <div className="h-14 shrink-0 px-4 flex items-center justify-between border-b border-border">
            <Brand />
            <IconButton title="Close the menu" onClick={() => dialog.current?.close()} className="w-11 h-11 -mr-2"><X size={20} /></IconButton>
          </div>
          <Navigation />
        </div>
      </dialog>
    </header>
  )
}
