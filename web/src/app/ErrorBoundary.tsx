import { Component, type ReactNode } from "react";

export class ErrorBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  override state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  override render() {
    if (!this.state.failed) return this.props.children;
    return (
      <main className="mx-auto max-w-md p-8">
        <h1>This page stopped working</h1>
        <p className="my-3">Your saved data is not affected. Reload the page to continue.</p>
        <button type="button" onClick={() => window.location.reload()} className="rounded-md bg-sign px-4 py-2 font-semibold text-sign-ink">
          Reload
        </button>
      </main>
    );
  }
}
