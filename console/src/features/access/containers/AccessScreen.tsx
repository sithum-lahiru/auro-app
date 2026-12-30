import { useState } from "react";
import { AstryxTheme } from "../../../shared/components/astryx/AstryxTheme";
import { PageHeader } from "../../../shared/components/layout/PageHeader";
import { PanelSection, type PanelTarget } from "../sections/PanelSection";
import { PermissionsSection } from "../sections/PermissionsSection";
import { RequestsSection } from "../sections/RequestsSection";
import { TabsSection } from "../sections/TabsSection";
import type { AccessSearch } from "../utils/search-params";

export type AccessScreenProps = {
  search: AccessSearch;
  /** A tab or filter changed. */
  onFilter: (search: AccessSearch) => void;
  /** Opens an item or request, or closes it with none. */
  onOpen: (id: string | undefined) => void;
};

/**
 * What each agent and MCP server may use, and the requests waiting for a
 * person. It's a trial on demo data, built with Astryx, and it enforces nothing.
 */
export function AccessScreen({ search, onFilter, onOpen }: AccessScreenProps) {
  // A step being taken isn't in the URL: a link to a half-filled form means nothing.
  const [flow, setFlow] = useState<PanelTarget>();
  const { open, ...filters } = search;
  const target = flow ?? (open ? { type: "open" as const, id: open } : undefined);

  function go(next: PanelTarget) {
    if (next.type === "open") {
      setFlow(undefined);
      onOpen(next.id);
    } else {
      setFlow(next);
    }
  }
  function close() {
    setFlow(undefined);
    if (open) onOpen(undefined);
  }

  return (
    <AstryxTheme>
      <div className="flex flex-col gap-8">
        <div className="flex flex-col gap-5">
          <PageHeader title="Access Control" />
          <TabsSection
            tab={search.tab ?? "permissions"}
            onChange={(tab) => onFilter(tab === "approvals" ? { tab } : {})}
          />
        </div>
        {search.tab === "approvals" ? (
          <RequestsSection
            status={search.request ?? "waiting"}
            q={search.q ?? ""}
            onStatusChange={(status) =>
              onFilter({ ...filters, request: status === "waiting" ? undefined : status })
            }
            onSearchChange={(q) => onFilter({ ...filters, q: q || undefined })}
            onOpen={onOpen}
          />
        ) : (
          <PermissionsSection
            status={search.status ?? "new"}
            kind={search.kind ?? "all"}
            q={search.q ?? ""}
            onStatusChange={(status) =>
              onFilter({ ...filters, status: status === "new" ? undefined : status })
            }
            onKindChange={(kind) =>
              onFilter({ ...filters, kind: kind === "all" ? undefined : kind })
            }
            onSearchChange={(q) => onFilter({ ...filters, q: q || undefined })}
            onOpen={onOpen}
            onAdd={() => go({ type: "server" })}
            onApprove={(ids) => go({ type: "approve", ids })}
            onStop={(ids) => go({ type: "stop", ids })}
          />
        )}
      </div>
      <PanelSection
        target={target}
        onTarget={go}
        onClose={close}
        onCancel={() => setFlow(undefined)}
        onServerAdded={(id) => {
          setFlow(undefined);
          onFilter({ status: "active", open: id });
        }}
      />
    </AstryxTheme>
  );
}
