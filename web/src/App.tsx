import { BrowserRouter, Routes, Route, Navigate, useLocation } from "react-router-dom"
import { Toaster } from "react-hot-toast"
import { lazy, Suspense, useEffect } from "react"

import { useAuthStore } from "./stores/authStore"
import { LoadError } from "./components/ui/LoadError"
import { Layout } from "./components/layout/Layout"
import { pageTitle } from "./components/layout/navItems"

// The browser loads the code of a page when the page opens.
const LoginPage = lazy(async () => ({ default: (await import("./pages/auth/LoginPage")).LoginPage }))
const DashboardPage = lazy(async () => ({ default: (await import("./pages/dashboard/DashboardPage")).DashboardPage }))
const InstancesPage = lazy(async () => ({ default: (await import("./pages/instances/InstancesPage")).InstancesPage }))
const MessagesPage = lazy(async () => ({ default: (await import("./pages/messages/MessagesPage")).MessagesPage }))
const ContactsPage = lazy(async () => ({ default: (await import("./pages/contacts/ContactsPage")).ContactsPage }))
const FilesPage = lazy(async () => ({ default: (await import("./pages/files/FilesPage")).FilesPage }))
const WarmingPage = lazy(async () => ({ default: (await import("./pages/warming/WarmingPage")).WarmingPage }))
const BlastPage = lazy(async () => ({ default: (await import("./pages/blast/BlastPage")).BlastPage }))
const OutboxPage = lazy(async () => ({ default: (await import("./pages/outbox/OutboxPage")).OutboxPage }))
const AdminUsersPage = lazy(async () => ({ default: (await import("./pages/admin/AdminUsersPage")).AdminUsersPage }))
const ProfilePage = lazy(async () => ({ default: (await import("./pages/profile/ProfilePage")).ProfilePage }))
const SystemPage = lazy(async () => ({ default: (await import("./pages/system/SystemPage")).SystemPage }))

function ProtectedRoute({ children }: { children: React.ReactNode }) {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated)
  if (!isAuthenticated) return <Navigate to="/login" replace />
  return <>{children}</>
}

function GuestRoute({ children }: { children: React.ReactNode }) {
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated)
  if (isAuthenticated) return <Navigate to="/" replace />
  return <>{children}</>
}

function PageTitle() {
  const { pathname } = useLocation()
  useEffect(() => {
    document.title = pageTitle(pathname)
  }, [pathname])
  return null
}

export default function App() {
  const { sessionChecked, sessionError, fetchProfile } = useAuthStore()

  // The page cannot read the HttpOnly session cookie, so it asks the server.
  useEffect(() => {
    fetchProfile()
  }, [fetchProfile])

  // The routes would send a signed-in user to the login page before the answer.
  if (!sessionChecked) return sessionError ? <LoadError message={sessionError} onRetry={fetchProfile} /> : null

  return (
    <BrowserRouter>
      <PageTitle />
      <Toaster
        position="top-right"
        toastOptions={{
          style: {
            background: "var(--color-bg-card)",
            color: "var(--color-cyber-green)",
            border: "1px solid var(--color-field)",
            fontFamily: "var(--font-mono)",
            fontSize: "13px",
          },
        }}
      />
      <Routes>
        {/* Guest routes */}
        <Route path="/login" element={<GuestRoute><Suspense><LoginPage /></Suspense></GuestRoute>} />

        {/* Protected routes */}
        <Route
          element={
            <ProtectedRoute>
              <Layout />
            </ProtectedRoute>
          }
        >
          <Route path="/" element={<DashboardPage />} />
          <Route path="/instances" element={<InstancesPage />} />
          <Route path="/messages" element={<MessagesPage />} />
          <Route path="/contacts" element={<ContactsPage />} />
          <Route path="/files" element={<FilesPage />} />
          <Route path="/warming/rooms" element={<WarmingPage />} />
          <Route path="/blast" element={<BlastPage />} />
          <Route path="/outbox" element={<OutboxPage />} />
          <Route path="/admin/users" element={<AdminUsersPage />} />
          <Route path="/profile" element={<ProfilePage />} />
          <Route path="/system" element={<SystemPage />} />
        </Route>

        {/* Catch-all */}
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  )
}
