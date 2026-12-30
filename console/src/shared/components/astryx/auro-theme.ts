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
      // At least 60px wide, so a short word doesn't make a small target.
      "variant:primary": { minWidth: "60px" },
      "variant:destructive": {
        minWidth: "60px",
        backgroundColor: "var(--color-danger)",
        color: "var(--color-danger-ink)",
      },
    },
    // 16px, and as tall with its margins as the title's line, so they stay level.
    "banner-icon": {
      base: { width: "16px", height: "16px", fontSize: "16px", marginBlock: "2px" },
    },
    // The full-width one is in side panels, so it has their padding.
    banner: { "container:section": { paddingInline: "24px" } },
    // In a list of details the values stand out, not their labels. Astryx has it the
    // other way round. A label reads the first token, and Text in a value the second.
    "metadata-list": {
      base: { "--font-weight-medium": "400", "--text-body-weight": "500", fontWeight: "500" },
    },
    // Between a toggle and its text. Astryx's is 8px.
    "switch-field": { base: { gap: "12px" } },
    // The line under the open tab is copper.
    "tab-indicator": { selected: { backgroundColor: "var(--color-lit)" } },
    // The line is as under the console's own table headers.
    "table-header-cell": { base: { borderBottomWidth: "2px", color: "var(--color-ink-subtle)" } },
    // 10px above and below, 2px more than Astryx's. The console's own tables have 13px.
    // The row's hover colour is solid, so it stops at the cells. Buttons in a row would
    // be painted over with it.
    "table-cell": { base: { paddingBlock: "10px", "--color-overlay-hover": "rgb(0 0 0 / 5%)" } },
    "table-row": { base: { "--color-overlay-hover": "var(--color-table-hover)" } },
    // Side panels slide in and out, and the page behind dims with them. Astryx's curve
    // is mostly over in the first 0.1s, too quick to notice. Set as tokens, so the
    // panel still doesn't slide for people who ask for less motion.
    drawer: {
      base: {
        "--duration-medium": "400ms",
        "--ease-standard": "cubic-bezier(0.4, 0, 0.2, 1)",
        // For the header, body and footer alike. Astryx's is 16px.
        paddingInline: "24px",
      },
    },
    // An open dropdown's list has the corners of its box, so it covers the box's own.
    "selector-popup": { base: { borderRadius: "var(--radius-md)" } },
    // A menu's list looks like a dropdown's.
    popover: { base: { borderRadius: "var(--radius-md)" } },
    "dropdown-menu": {
      base: { borderRadius: "var(--radius-md)", gap: "0px", padding: "4px 5px" },
    },
    // An empty dropdown's hint. Astryx draws it, and the ones below, in text-secondary.
    selector: { base: { "--color-text-secondary": "var(--color-ink-placeholder)" } },
    // 12px at the sides, as dropdowns have. Astryx's is 8px.
    "text-input": {
      base: { paddingInline: "12px", "--color-text-secondary": "var(--color-ink-placeholder)" },
    },
    "text-area-control": {
      base: { paddingInline: "12px", "--color-text-secondary": "var(--color-ink-placeholder)" },
    },
    "text-area-counter": { base: { insetInlineEnd: "12px" } },
  },
});
