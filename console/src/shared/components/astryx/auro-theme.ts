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
    "--color-accent": "#165a60",
    // Paler than accent-soft, so an icon's tile still shows on a ticked row.
    "--color-accent-muted": "var(--color-teal-50)",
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
    "--color-error": "var(--color-danger)",
    "--color-on-error": "var(--color-danger-ink)",
    "--radius-element": "var(--radius-md)",
    "--radius-container": "var(--radius-panel)",
    "--shadow-med": "var(--shadow-md)",
    "--shadow-high": "var(--shadow-md)",
    "--font-family-body": "var(--font-sans)",
    "--font-family-heading": "var(--font-sans)",
    "--font-family-code": "var(--font-mono)",
  },
  // Flat, and in the console's own Button's colours. The outline is drawn as a
  // shadow, so it adds nothing to the size.
  components: {
    button: {
      base: { borderRadius: "var(--radius-md)" },
      "variant:secondary": {
        backgroundColor: "transparent",
        boxShadow: "inset 0 0 0 1px var(--color-control-line)",
      },
      "variant:destructive": {
        backgroundColor: "var(--color-danger)",
        color: "var(--color-danger-ink)",
      },
    },
    // The line under the open tab is copper.
    "tab-indicator": { selected: { backgroundColor: "var(--color-lit)" } },
    // The line is as under the console's own table headers.
    "table-header-cell": { base: { borderBottomWidth: "2px", color: "var(--color-ink-subtle)" } },
    // 10px above and below, 2px more than Astryx's. The console's own tables have 13px.
    // The row's hover colour is solid, so it stops at the cells. Buttons in a row would
    // be painted over with it.
    "table-cell": { base: { paddingBlock: "10px", "--color-overlay-hover": "rgb(0 0 0 / 5%)" } },
    "table-row": { base: { "--color-overlay-hover": "var(--color-row-hover)" } },
    // An open dropdown's list has the corners of its box, so it covers the box's own.
    "selector-popup": { base: { borderRadius: "var(--radius-md)" } },
    // 12px at the sides, as dropdowns have. Astryx's is 8px.
    "text-input": { base: { paddingInline: "12px" } },
    "text-area-control": { base: { paddingInline: "12px" } },
    "text-area-counter": { base: { insetInlineEnd: "12px" } },
  },
});
