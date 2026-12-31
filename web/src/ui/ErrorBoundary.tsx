import { Component, type ErrorInfo, type ReactNode } from "react";
import { logger } from "../lib/logger";

interface Props {
  children: ReactNode;
  fallback?: ReactNode;
}

interface State {
  hasError: boolean;
  message: string;
}

/**
 * App-level React error boundary. Prefer this over try/catch around JSX
 * (see react-hooks/error-boundaries).
 */
export class ErrorBoundary extends Component<Props, State> {
  state: State = { hasError: false, message: "" };

  static getDerivedStateFromError(error: Error): State {
    return { hasError: true, message: error.message || "Something went wrong" };
  }

  componentDidCatch(error: Error, info: ErrorInfo): void {
    logger.error("react_error_boundary", {
      message: error.message,
      componentStack: info.componentStack ?? "",
    });
  }

  render(): ReactNode {
    if (this.state.hasError) {
      return (
        this.props.fallback ?? (
          <main className="app" role="alert">
            <header className="brand">
              <h1>AgentCity</h1>
              <p>UI crashed — reload to recover.</p>
              <p>{this.state.message}</p>
            </header>
          </main>
        )
      );
    }
    return this.props.children;
  }
}
