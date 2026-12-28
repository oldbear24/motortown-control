import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { ErrorBoundary } from "../app/ErrorBoundary";
import { applyTheme } from "../app/theme";
import { FeedbackProvider } from "../components/ui";
import "../styles.css";
import { DesktopApp } from "./DesktopApp";

applyTheme();
const client = new QueryClient({ defaultOptions: { queries: { networkMode: "always", refetchOnWindowFocus: false } } });
const root = document.getElementById("root");
if (!root) throw new Error("missing root element");
createRoot(root).render(
  <StrictMode>
    <ErrorBoundary>
      <QueryClientProvider client={client}>
        <FeedbackProvider>
          <DesktopApp />
        </FeedbackProvider>
      </QueryClientProvider>
    </ErrorBoundary>
  </StrictMode>,
);
