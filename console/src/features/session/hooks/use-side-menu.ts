import { useState } from "react";

const key = "auro.side-menu";

// A browser can refuse storage. The menu still works then, and starts open.
function readCollapsed(): boolean {
  try {
    return localStorage.getItem(key) === "collapsed";
  } catch {
    return false;
  }
}

function saveCollapsed(isCollapsed: boolean) {
  try {
    localStorage.setItem(key, isCollapsed ? "collapsed" : "open");
  } catch {
    // Not remembered, which is all that's lost.
  }
}

/** Whether the side menu is collapsed to its icons, remembered in this browser. */
export function useSideMenu() {
  const [isCollapsed, setIsCollapsed] = useState(readCollapsed);
  const toggle = () => {
    saveCollapsed(!isCollapsed);
    setIsCollapsed(!isCollapsed);
  };
  return { isCollapsed, toggle };
}
