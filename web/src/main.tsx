import { QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { cityIdFromPath } from "./lib/remoteCity";
import { CityPage } from "./pages/CityPage";
import { createQueryClient } from "./queries/queryClient";
import { ErrorBoundary } from "./ui/ErrorBoundary";
import "./styles.css";

const root = document.getElementById("root");
if (!root) {
  throw new Error("root element missing");
}

// The only address with a page of its own is a synced city's.
const cityId = cityIdFromPath(window.location.pathname);
const queryClient = createQueryClient();

createRoot(root).render(
  <StrictMode>
    <ErrorBoundary>
      <QueryClientProvider client={queryClient}>
        {cityId ? <CityPage cityId={cityId} /> : <App />}
      </QueryClientProvider>
    </ErrorBoundary>
  </StrictMode>,
);
