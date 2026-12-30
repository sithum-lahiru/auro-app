/**
 * Keeps the width of the page's scrollbar in --scrollbar-width. An open side panel
 * covers the scrollbar, and tokens.css holds the page in place by that much. It's 0
 * where scrollbars take no room, and isn't measured while a panel has it hidden.
 */
export function trackScrollbarWidth() {
  const root = document.documentElement;
  new ResizeObserver(() => {
    if (root.querySelector("dialog:modal")) return;
    root.style.setProperty("--scrollbar-width", `${window.innerWidth - root.clientWidth}px`);
  }).observe(root);
}
