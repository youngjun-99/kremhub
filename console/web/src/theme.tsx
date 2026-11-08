// Dark mode as <html data-theme>, persisted in localStorage, defaulting to the system preference.
import { useEffect, useState } from "react";
import { useLang } from "./i18n";
import { Icon } from "./icons";

const STORAGE_KEY = "dotgan_theme";

function isDark(): boolean {
  return document.documentElement.dataset.theme === "dark";
}

export function ThemeToggle() {
  const { t } = useLang();
  const [dark, setDark] = useState(isDark);

  useEffect(() => {
    document.documentElement.dataset.theme = dark ? "dark" : "light";
    try {
      localStorage.setItem(STORAGE_KEY, dark ? "dark" : "light");
    } catch {
      // private mode: the choice lasts for this page only
    }
    // keep the browser chrome (mobile address bar) in step with the page
    const meta = document.querySelector('meta[name="theme-color"]');
    meta?.setAttribute(
      "content",
      getComputedStyle(document.documentElement).getPropertyValue("--color-bg").trim(),
    );
  }, [dark]);

  const label = dark ? t("themeToLight") : t("themeToDark");
  return (
    <button
      type="button"
      className="btn btn-ghost btn-icon"
      onClick={() => setDark((d) => !d)}
      title={label}
      aria-label={label}
    >
      <Icon name={dark ? "sun" : "moon"} className="h-[18px]! w-[18px]!" />
    </button>
  );
}
