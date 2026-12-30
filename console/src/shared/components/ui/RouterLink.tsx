/**
 * A link with no look of its own, for a control that brings its own, such as Astryx's
 * Button: `<Button as={RouterLink} href="…" />`. It navigates through RouterBridge, as
 * `Link` does, so the page doesn't reload.
 */
export { Link as RouterLink } from "react-aria-components";
