import { BrowserRouter, Routes, Route, Navigate, useLocation } from "react-router-dom"
import { Toaster } from "react-hot-toast"
import { useEffect } from "react"

import { useAuthStore } from "./stores/authStore"
import { LoadError } from "./components/ui/LoadError"
import { Layout } from "./components/layout/Layout"
import { pageTitle } from "./components/layout/navItems"
import { LoginPage } from "./pages/auth/LoginPage"
import { DashboardPage } from "./pages/dashboard/DashboardPage"
import { InstancesPage } from "./pages/instances/InstancesPage"
import { MessagesPage } from "./pages/messages/MessagesPage"
import { ContactsPage } from "./pages/contacts/ContactsPage"
import { FilesPage } from "./pages/files/FilesPage"
import { WarmingPage } from "./pages/warming/WarmingPage"
import { BlastPage } from "./pages/blast/BlastPage"
import { OutboxPage } from "./pages/outbox/OutboxPage"
import { AdminUsersPage } from "./pages/admin/AdminUsersPage"
import { ProfilePage } from "./pages/profile/ProfilePage"
import { SystemPage } from "./pages/system/SystemPage"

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
            background: "#111111",
            color: "#00ff41",
            border: "1px solid #1f1f1f",
            fontFamily: "JetBrains Mono, monospace",
            fontSize: "13px",
          },
        }}
      />
      <Routes>
        {/* Guest routes */}
        <Route path="/login" element={<GuestRoute><LoginPage /></GuestRoute>} />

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
