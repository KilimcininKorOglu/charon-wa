import {
  LayoutDashboard,
  Smartphone,
  MessageSquare,
  BookUser,
  FolderOpen,
  Flame,
  Rocket,
  Mail,
  Users,
  UserCircle,
  Settings,
} from "lucide-react"

export const navItems = [
  { to: "/", icon: LayoutDashboard, label: "Dashboard" },
  { to: "/instances", icon: Smartphone, label: "Instances" },
  { to: "/messages", icon: MessageSquare, label: "Messages" },
  { to: "/contacts", icon: BookUser, label: "Contacts" },
  { to: "/files", icon: FolderOpen, label: "Files" },
  { to: "/warming/rooms", icon: Flame, label: "Warming" },
  { to: "/blast", icon: Rocket, label: "Blast" },
  { to: "/outbox", icon: Mail, label: "Outbox" },
]

export const adminItems = [
  { to: "/admin/users", icon: Users, label: "Users" },
]

export const bottomItems = [
  { to: "/profile", icon: UserCircle, label: "Profile" },
  { to: "/system", icon: Settings, label: "System" },
]

/** Title of the browser tab. A page that is not in the menu has the name only. */
export function pageTitle(pathname: string): string {
  const page = [...navItems, ...adminItems, ...bottomItems].find((item) => item.to === pathname)
  return page ? `${page.label} | Charon` : "Charon"
}
