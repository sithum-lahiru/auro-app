export type OrganisationNameProps = { name: string };

/** The organisation's name, at the top of the sidebar's footer. */
export function OrganisationName({ name }: OrganisationNameProps) {
  return <p className="text-sm text-ink-muted">{name}</p>;
}
