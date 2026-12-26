import "./index.css"; // first: declares the cascade-layer order
import { LinkProvider } from "@astryxdesign/core/Link";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import { LangProvider } from "./i18n";
import { AppLink } from "./route";
import { ThemeProvider } from "./theme";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <LangProvider>
      <ThemeProvider>
        <LinkProvider component={AppLink}>
          <App />
        </LinkProvider>
      </ThemeProvider>
    </LangProvider>
  </StrictMode>,
);
