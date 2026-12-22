import { useRef } from "react";
import { Menu } from "../../../shared/components/ui";
import { initials } from "../utils/initials";

export type CurrentUserProps = { displayName: string };

/**
 * Who is signed in, for the sidebar's footer: their initials in a circle, since
 * the API has no picture, and their name. It opens a menu. Settings and Account
 * have no screens yet, so they show but can't be chosen. Logging out is a plain
 * form POST, because the Go server ends the session and sends the browser on to
 * the issuer.
 */
export function CurrentUser({ displayName }: CurrentUserProps) {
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
        className="w-full"
      >
        <span
          aria-hidden="true"
          className="flex size-8 flex-none items-center justify-center rounded-full bg-accent text-sm font-medium text-accent-ink"
        >
          {initials(displayName)}
        </span>
        <span className="min-w-0 truncate font-medium">{displayName}</span>
      </Menu>
      <form ref={logOut} method="post" action="/auth/logout" hidden />
    </>
  );
}
