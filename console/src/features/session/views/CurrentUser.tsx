import { Button } from "../../../shared/components/ui";

export type CurrentUserProps = {
  displayName: string;
  roles: string[];
};

/**
 * Who is signed in, for the sidebar's footer. Signing out is a plain form POST,
 * because the Go server ends the session and sends the browser on to the issuer.
 */
export function CurrentUser(props: CurrentUserProps) {
  const { displayName, roles } = props;
  return (
    <div className="flex flex-col items-start gap-3">
      <div className="flex flex-col">
        <span className="text-base font-medium">{displayName}</span>
        <span className="text-sm text-ink-muted">
          {roles.length > 0 ? roles.join(", ") : "No role"}
        </span>
      </div>
      <form method="post" action="/auth/logout">
        <Button type="submit" variant="secondary">
          Sign out
        </Button>
      </form>
    </div>
  );
}
