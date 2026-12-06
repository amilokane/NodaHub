import { Component, type ErrorInfo, type ReactNode } from "react";
import i18n from "../i18n";

interface Props {
  children: ReactNode;
}

interface State {
  hasError: boolean;
  isChunkError: boolean;
}

function isChunkLoadError(error: Error): boolean {
  const message = error.message || "";
  return (
    error.name === "ChunkLoadError" ||
    message.includes("Failed to fetch dynamically imported module") ||
    message.includes("Importing a module script failed") ||
    message.includes("error loading dynamically imported module")
  );
}

export class ErrorBoundary extends Component<Props, State> {
  state: State = { hasError: false, isChunkError: false };

  static getDerivedStateFromError(error: Error): State {
    return { hasError: true, isChunkError: isChunkLoadError(error) };
  }

  componentDidCatch(_error: Error, _info: ErrorInfo) {
    // Keep error handling silent in production console; UI offers reload recovery.
  }

  render() {
    if (!this.state.hasError) {
      return this.props.children;
    }
    const title = this.state.isChunkError
      ? i18n.t("errorBoundary.chunkTitle")
      : i18n.t("errorBoundary.title");
    const desc = this.state.isChunkError
      ? i18n.t("errorBoundary.chunkDesc")
      : i18n.t("errorBoundary.desc");
    return (
      <div
        role="alert"
        style={{
          minHeight: "60vh",
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          justifyContent: "center",
          gap: "0.75rem",
          padding: "2rem",
          textAlign: "center",
        }}
      >
        <h2>{title}</h2>
        <p style={{ maxWidth: "30rem", opacity: 0.8 }}>{desc}</p>
        <button
          type="button"
          className="btn primary"
          onClick={() => location.reload()}
        >
          {i18n.t("errorBoundary.reload")}
        </button>
      </div>
    );
  }
}
