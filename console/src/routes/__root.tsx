import { createRootRoute, Outlet } from "@tanstack/react-router";

// The frame around every screen arrives with the first feature. Until then
// the root route only places the matched page.
export const Route = createRootRoute({ component: Outlet });
