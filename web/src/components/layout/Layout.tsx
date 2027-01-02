import { Suspense } from "react"
import { Outlet, useLocation } from "react-router-dom"
import { Card } from "../ui/Card"
import { ErrorBoundary } from "./ErrorBoundary"
import { MobileNav, Sidebar } from "./Sidebar"

export function Layout() {
  const { pathname } = useLocation()
  return (
    <div className="min-h-dvh bg-bg-primary">
      <a href="#content" className="sr-only focus:not-sr-only focus:fixed focus:z-50 focus:m-2 focus:px-4 focus:py-2 focus:bg-bg-card focus:text-sm">Skip to the page</a>
      <Sidebar />
      <MobileNav />
      <main id="content" tabIndex={-1} className="lg:ml-56 p-4 lg:p-6 focus:outline-none">
        {/* The key lets another page open after one failed. */}
        <ErrorBoundary key={pathname}>
          <Suspense fallback={<Card className="animate-pulse"><div className="h-60 bg-bg-hover rounded" /></Card>}>
            <Outlet />
          </Suspense>
        </ErrorBoundary>
      </main>
    </div>
  )
}
