import { QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createQueryClient } from "./queries/queryClient";
import { Root } from "./Root";
import { ErrorBoundary } from "./ui/ErrorBoundary";
import "./styles.css";

const root = document.getElementById("root");
if (!root) {
  throw new Error("root element missing");
}

// Set when the app is built to be served by the sync server's site.
const hosted = import.meta.env.VITE_AGENTCITY_HOSTED === "true";
const queryClient = createQueryClient();

createRoot(root).render(
  <StrictMode>
    <ErrorBoundary>
      <QueryClientProvider client={queryClient}>
        <Root pathname={window.location.pathname} hosted={hosted} />
      </QueryClientProvider>
    </ErrorBoundary>
  </StrictMode>,
);
