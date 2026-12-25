// Light/dark mode: <html data-theme> (set in index.html before first paint) and
// the Astryx Theme stay in step; the choice persists in localStorage.
import { Theme } from "@astryxdesign/core/theme";
import { IconButton } from "@astryxdesign/core/IconButton";
import { Moon, Sun } from "lucide-react";
import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { useLang } from "./i18n";
import { kremistryTheme } from "./theme/kremistryTheme";

const STORAGE_KEY = "kremistry_theme";

type Mode = "light" | "dark";
const ModeContext = createContext<{ mode: Mode; toggle: () => void }>(null!);

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [mode, setMode] = useState<Mode>(() =>
    document.documentElement.dataset.theme === "dark" ? "dark" : "light",
  );

  useEffect(() => {
    document.documentElement.dataset.theme = mode;
    // keep the browser chrome (mobile address bar) in step with the page
    document
      .querySelector('meta[name="theme-color"]')
      ?.setAttribute("content", mode === "dark" ? "#17191c" : "#f8f9fa");
  }, [mode]);

  const toggle = () => {
    const next = mode === "dark" ? "light" : "dark";
    try {
      localStorage.setItem(STORAGE_KEY, next);
    } catch {
      // private mode: the choice lasts for this page only
    }
    setMode(next);
  };

  return (
    <ModeContext.Provider value={{ mode, toggle }}>
      <Theme theme={kremistryTheme} mode={mode}>
        {children}
      </Theme>
    </ModeContext.Provider>
  );
}

export function ThemeToggle() {
  const { t } = useLang();
  const { mode, toggle } = useContext(ModeContext);
  const label = mode === "dark" ? t("themeToLight") : t("themeToDark");
  return (
    <IconButton
      label={label}
      tooltip={label}
      variant="ghost"
      onClick={toggle}
      icon={mode === "dark" ? <Sun size={18} strokeWidth={1.75} /> : <Moon size={18} strokeWidth={1.75} />}
    />
  );
}
