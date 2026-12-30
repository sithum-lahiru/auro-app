import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./app";
import "./shared/styles/tokens.css";
import { trackScrollbarWidth } from "./shared/utils/scrollbar-width";

const root = document.getElementById("root");
if (!root) {
  throw new Error("index.html has no #root element");
}

trackScrollbarWidth();
createRoot(root).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
