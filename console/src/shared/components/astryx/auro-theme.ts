import { defineTheme } from "@astryxdesign/core/theme";
import { neutralTheme } from "@astryxdesign/theme-neutral";
import { astryxIcons } from "./icons";

// Astryx's neutral theme with the console's tokens (shared/styles/tokens.css),
// so this page matches the screens beside it. The accent is the exception: both
// systems call it --color-accent, so reading ours here would read itself, and
// it's given as its value instead.
export const auroTheme = defineTheme({
  name: "auro",
  extends: neutralTheme,
  icons: astryxIcons,
  tokens: {
    "--color-accent": "#6c12ba",
    "--color-accent-muted": "var(--color-accent-soft)",
    "--color-on-accent": "var(--color-accent-ink)",
    "--color-text-accent": "var(--color-accent-text)",
    "--color-icon-accent": "var(--color-accent-text)",
    "--color-text-primary": "var(--color-ink)",
    "--color-text-secondary": "var(--color-ink-muted)",
    "--color-icon-primary": "var(--color-ink)",
    "--color-icon-secondary": "var(--color-ink-muted)",
    "--color-background-body": "var(--color-canvas)",
    "--color-background-surface": "var(--color-surface)",
    "--color-background-card": "var(--color-surface)",
    "--color-background-popover": "var(--color-surface)",
    "--color-background-muted": "var(--color-surface-2)",
    "--color-border": "var(--color-line)",
    "--color-border-control": "var(--color-field-line)",
    "--color-text-success": "var(--color-positive-text)",
    "--color-text-error": "var(--color-danger-text)",
    "--color-text-warning": "var(--color-warn-text)",
    "--color-text-info": "var(--color-info-text)",
    "--color-info-muted": "var(--color-info-soft)",
    "--color-success-muted": "var(--color-positive-soft)",
    "--color-error-muted": "var(--color-danger-soft)",
    "--color-warning-muted": "var(--color-warn-soft)",
    "--color-on-info-muted": "var(--color-ink)",
    "--color-on-success-muted": "var(--color-ink)",
    "--color-on-error-muted": "var(--color-ink)",
    "--color-on-warning-muted": "var(--color-ink)",
    // The height of buttons, tabs and inputs, as the console's own Button: 32px
    // small and 40px otherwise. Astryx's are 28, 32 and 36.
    "--size-element-sm": "32px",
    "--size-element-md": "40px",
    "--size-element-lg": "44px",
    "--font-family-body": "var(--font-sans)",
    "--font-family-heading": "var(--font-sans)",
    "--font-family-code": "var(--font-mono)",
  },
  // Raised like the console's own Button, and flat while pressed. A ghost button
  // has no surface to raise.
  components: {
    button: {
      "variant:primary": { boxShadow: "var(--shadow-button)", ":active": { boxShadow: "none" } },
      "variant:secondary": {
        boxShadow: "var(--shadow-button-soft)",
        ":active": { boxShadow: "none" },
      },
      "variant:destructive": {
        boxShadow: "var(--shadow-button-soft)",
        ":active": { boxShadow: "none" },
      },
    },
    // The line is as under the console's own table headers.
    "table-header-cell": { base: { borderBottomWidth: "2px", color: "var(--color-ink-subtle)" } },
    // 10px above and below, 2px more than Astryx's. The console's own tables have 13px.
    "table-cell": { base: { paddingBlock: "10px" } },
    // A row's hover, at half the strength of Astryx's.
    "table-row": { base: { "--color-overlay-hover": "rgb(0 0 0 / 2.5%)" } },
    // 12px at the sides, as dropdowns have. Astryx's is 8px.
    "text-input": { base: { paddingInline: "12px" } },
    "text-area-control": { base: { paddingInline: "12px" } },
    "text-area-counter": { base: { insetInlineEnd: "12px" } },
  },
});
