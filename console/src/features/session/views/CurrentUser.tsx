import { Button, Text } from "../../../shared/components/ui";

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
    <div className="flex items-center justify-between gap-3">
      <div className="flex min-w-0 flex-col">
        <span className="text-base font-medium">{displayName}</span>
        <Text variant="caption">{roles.length > 0 ? roles.join(", ") : "No role"}</Text>
      </div>
      <form method="post" action="/auth/logout">
        <Button type="submit" variant="secondary" size="sm">
          Sign out
        </Button>
      </form>
    </div>
  );
}
