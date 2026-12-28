import { useRef } from "react";
import { Menu } from "../../../shared/components/ui";
import { initials } from "../utils/initials";

export type CurrentUserProps = {
  displayName: string;
  /** Shows only the initials. The name stays for screen readers, and on hover. */
  isCollapsed?: boolean;
};

/**
 * Who is signed in, for the sidebar's footer: their initials in a circle, since
 * the API has no picture, and their name. It opens a menu. Settings and Account
 * have no screens yet, so they show but can't be chosen. Logging out is a plain
 * form POST, because the Go server ends the session and sends the browser on to
 * the issuer.
 */
export function CurrentUser({ displayName, isCollapsed }: CurrentUserProps) {
  const logOut = useRef<HTMLFormElement>(null);
  return (
    <>
      <Menu
        label="Your account"
        options={[
          { id: "settings", label: "Settings", icon: "settings" },
          { id: "account", label: "Account", icon: "person" },
          {
            id: "log-out",
            label: "Log out",
            icon: "log-out",
            onAction: () => logOut.current?.requestSubmit(),
          },
        ]}
        isCompact={isCollapsed}
        className="w-full"
      >
        <span
          aria-hidden="true"
          title={isCollapsed ? displayName : undefined}
          className="flex size-8 flex-none items-center justify-center rounded-full border border-neutral-50/70 bg-linear-to-br from-neutral-50/75 via-neutral-50/20 to-neutral-50/45 text-sm font-medium text-accent-text shadow-(--shadow-glass) backdrop-blur-md"
        >
          {initials(displayName)}
        </span>
        <span className={isCollapsed ? "sr-only" : "min-w-0 truncate font-medium"}>
          {displayName}
        </span>
      </Menu>
      <form ref={logOut} method="post" action="/auth/logout" hidden />
    </>
  );
}
