import { Component, type ReactNode } from "react"
import { Button } from "../ui/Button"

/** Shows a text in place of a page that fails. Without it React removes the whole UI. */
export class ErrorBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  render() {
    if (!this.state.failed) return this.props.children
    return (
      <div role="alert" className="flex flex-col items-start gap-4">
        <h2 className="text-xl font-bold text-cyber-danger">This page stopped working</h2>
        <p className="text-sm text-cyber-green-dim">Your last action may be complete. Check it before you repeat it.</p>
        <Button onClick={() => window.location.reload()}>Reload page</Button>
      </div>
    )
  }
}
