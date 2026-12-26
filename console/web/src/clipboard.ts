// copyText works in non-secure contexts too: navigator.clipboard only exists
// on HTTPS/localhost, but the console is typically served over plain HTTP on a
// LAN, so fall back to a hidden textarea + execCommand there.
export async function copyText(text: string): Promise<boolean> {
  if (window.isSecureContext && navigator.clipboard) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // fall through to the legacy path
    }
  }
  const ta = document.createElement("textarea");
  ta.value = text;
  ta.setAttribute("readonly", "");
  ta.style.position = "fixed";
  ta.style.top = "0";
  ta.style.opacity = "0";
  // An open modal dialog makes the rest of the page inert, so the textarea
  // has to live inside it to take focus.
  const host = document.activeElement?.closest("dialog") ?? document.body;
  const focused = document.activeElement as HTMLElement | null;
  host.appendChild(ta);
  ta.focus();
  ta.select();
  ta.setSelectionRange(0, text.length);
  try {
    return document.execCommand("copy");
  } catch {
    return false;
  } finally {
    ta.remove();
    focused?.focus?.();
  }
}
