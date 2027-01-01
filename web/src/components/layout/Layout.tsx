import { Outlet, useLocation } from "react-router-dom"
import { ErrorBoundary } from "./ErrorBoundary"
import { Sidebar } from "./Sidebar"

export function Layout() {
  const { pathname } = useLocation()
  return (
    <div className="flex min-h-screen bg-bg-primary">
      <Sidebar />
      <main className="flex-1 ml-56 p-6">
        {/* The key lets another page open after one failed. */}
        <ErrorBoundary key={pathname}>
          <Outlet />
        </ErrorBoundary>
      </main>
    </div>
  )
}
