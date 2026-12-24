// Kremhub's Astryx theme. The colours are the Kremer homepage's own tokens
// (homepage/src/tokens.css): graphite and paper with one safety yellow. Yellow
// is floor tape: it marks where you are and nothing else.
import { defineTheme } from "@astryxdesign/core/theme";

const paper = "oklch(98.2% 0.002 260)";
const paper2 = "oklch(96% 0.003 260)";
const paper3 = "oklch(92.5% 0.004 260)";
const rule = "oklch(87% 0.004 260)";
const ink = "oklch(20% 0.006 260)";
const ink2 = "oklch(36% 0.006 260)";
const muted = "oklch(48% 0.006 260)";
const field = "oklch(23% 0.006 260)";
const field2 = "oklch(18% 0.006 260)";
const fieldInk = "oklch(98.2% 0.002 260)";
const fieldMuted = "oklch(80% 0.005 260)";
const fieldRule = "oklch(38% 0.006 260)";
const tape = "oklch(86% 0.16 95)";
const mark = "oklch(72% 0.16 82)";

const sans = {
  family: "Wanted Sans Variable",
  fallbacks:
    '"Wanted Sans", "Apple SD Gothic Neo", "Malgun Gothic", system-ui, sans-serif',
};

export const kremhubTheme = defineTheme({
  name: "kremhub",
  typography: {
    scale: { base: 14, ratio: 1.2 },
    body: sans,
    heading: { ...sans, weight: "semibold" },
    code: { family: "IBM Plex Mono", fallbacks: "ui-monospace, Consolas, monospace" },
  },
  motion: { fast: 120, medium: 220, slow: 420, ratio: 0.75 },
  tokens: {
    "--color-accent": [ink, tape],
    "--color-on-accent": [paper, ink],
    "--color-accent-muted": ["oklch(86% 0.16 95 / 0.3)", "oklch(86% 0.16 95 / 0.16)"],
    "--color-text-accent": ["oklch(44% 0.09 80)", tape],
    "--color-icon-accent": ["oklch(52% 0.11 80)", tape],
    "--focus-outline-color": "var(--color-accent)",

    "--color-background-body": [paper, field2],
    "--color-background-surface": ["#ffffff", field],
    "--color-background-card": ["#ffffff", field],
    "--color-background-popover": ["#ffffff", "oklch(27% 0.006 260)"],
    "--color-background-muted": [paper2, "oklch(28% 0.006 260)"],
    "--color-background-inverted": [ink, paper],
    "--color-neutral": [paper3, "oklch(33% 0.006 260)"],
    "--color-skeleton": [paper3, fieldRule],
    "--color-track": [paper3, fieldRule],
    "--color-overlay": ["oklch(20% 0.006 260 / 0.45)", "oklch(10% 0.006 260 / 0.65)"],
    "--color-overlay-hover": ["oklch(20% 0.006 260 / 0.05)", "oklch(98% 0.002 260 / 0.07)"],
    "--color-overlay-pressed": ["oklch(20% 0.006 260 / 0.1)", "oklch(98% 0.002 260 / 0.12)"],

    "--color-text-primary": [ink, fieldInk],
    "--color-text-secondary": [muted, fieldMuted],
    "--color-text-disabled": ["oklch(68% 0.005 260)", "oklch(56% 0.005 260)"],
    "--color-icon-primary": [ink, fieldInk],
    "--color-icon-secondary": [muted, fieldMuted],
    "--color-icon-disabled": ["oklch(68% 0.005 260)", "oklch(56% 0.005 260)"],

    "--color-border": [rule, "oklch(33% 0.006 260)"],
    "--color-border-emphasized": ["oklch(78% 0.005 260)", fieldRule],
    "--color-border-control": ["oklch(62% 0.006 260)", "oklch(58% 0.006 260)"],

    "--color-success": ["oklch(50% 0.12 150)", "oklch(50% 0.12 150)"],
    "--color-success-muted": ["oklch(94% 0.04 150)", "oklch(34% 0.05 150)"],
    "--color-text-green": ["oklch(42% 0.1 150)", "oklch(84% 0.11 150)"],
    "--color-icon-green": ["oklch(50% 0.12 150)", "oklch(74% 0.14 150)"],
    "--color-error": ["oklch(52% 0.19 27)", "oklch(56% 0.19 27)"],
    "--color-on-error": ["#ffffff", "#ffffff"],
    "--color-error-muted": ["oklch(95% 0.025 27)", "oklch(33% 0.07 27)"],
    "--color-text-red": ["oklch(47% 0.18 27)", "oklch(82% 0.1 27)"],
    "--color-icon-red": ["oklch(52% 0.19 27)", "oklch(72% 0.17 27)"],
    "--color-warning": [tape, tape],
    "--color-on-warning": [ink, ink],
    "--color-warning-muted": ["oklch(95% 0.06 95)", "oklch(35% 0.05 90)"],
    "--color-text-yellow": ["oklch(42% 0.09 75)", "oklch(90% 0.12 95)"],
    "--color-icon-yellow": ["oklch(58% 0.13 80)", mark],
    "--color-info": [ink2, fieldMuted],
    "--color-on-info": [paper, ink],
    "--color-info-muted": [paper2, "oklch(28% 0.006 260)"],
    "--color-text-blue": [ink, fieldInk],
    "--color-icon-blue": [muted, fieldMuted],

    "--radius-inner": "3px",
    "--radius-element": "4px",
    "--radius-container": "8px",
    "--radius-page": "8px",
    "--size-element-sm": "30px",
    "--size-element-md": "36px",
    "--size-element-lg": "44px",
  },
  components: {
    // The rail stays graphite in both modes, like the homepage's field.
    "app-shell-sidenav": {
      base: { colorScheme: "dark", backgroundColor: field, borderInlineEndWidth: "0" },
    },
    "app-shell-header": { base: { colorScheme: "dark", backgroundColor: field } },
    "mobile-nav-drawer": { base: { colorScheme: "dark", backgroundColor: field } },
  },
});
