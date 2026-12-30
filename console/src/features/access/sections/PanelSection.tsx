import { Drawer } from "@astryxdesign/core/Drawer";
import { EmptyState } from "@astryxdesign/core/EmptyState";
import { useToast } from "@astryxdesign/core/Toast";
import { useState } from "react";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import { useAccessQuery } from "../../../shared/hooks/use-access-query";
import { canDecideRequest, grantsLost } from "../../../shared/services/access/access-rules";
import {
  type ConnectionProblem,
  connectionProblems,
} from "../../../shared/services/access/access-service";
import type {
  AccessChange,
  AccessItem,
  AccessState,
} from "../../../shared/services/access/access-types";
import {
  countries,
  dataKinds,
  dummyServer,
  models,
  people,
} from "../../../shared/services/access/demo-data";
import { grantNames } from "../../../shared/utils/grants";
import { refusalOf } from "../../../shared/utils/refusal";
import { useAccessChangeMutation } from "../hooks/use-access-change-mutation";
import { useActor } from "../hooks/use-actor";
import { useConnectionTestMutation } from "../hooks/use-connection-test-mutation";
import { useRecentFailure } from "../hooks/use-recent-failure";
import { ApproveFlow } from "../views/ApproveFlow";
import { ItemPanel } from "../views/ItemPanel";
import { StopFlow, UnblockFlow } from "../views/NoteFlow";
import { RequestPanel } from "../views/RequestPanel";
import { ServerFlow } from "../views/ServerFlow";

/** What the side panel shows: an item or request from the URL, or a step being taken. */
export type PanelTarget =
  | { type: "open"; id: string }
  | { type: "approve"; ids: string[] }
  | { type: "stop"; ids: string[] }
  | { type: "unblock"; id: string }
  | { type: "server"; id?: string };

export type PanelSectionProps = {
  target: PanelTarget | undefined;
  onTarget: (target: PanelTarget) => void;
  onClose: () => void;
  /** Leaves a step, back to what was open under it, if anything was. */
  onCancel: () => void;
  /** A server was added, so the page should show where it is. */
  onServerAdded: (id: string) => void;
};

// The side panel's two widths: narrow for a plain form, wide for details and tools.
const widths = { narrow: 440, wide: 620 };

export function PanelSection(props: PanelSectionProps) {
  const { data } = useAccessQuery();
  const targetKey = props.target ? JSON.stringify(props.target) : "";
  // The last target stays while the panel slides out, so it doesn't empty first. What
  // was typed stays with it, so opening the same one again carries on from there.
  const [shown, setShown] = useState({ key: "", target: props.target });
  if (props.target && shown.key !== targetKey) {
    setShown({ key: targetKey, target: props.target });
  }
  const isOpen = props.target !== undefined && data !== undefined;

  return (
    <Drawer
      isOpen={isOpen}
      onOpenChange={(open) => {
        if (!open) props.onClose();
      }}
      label="Access details"
      width={shown.target?.type === "server" ? widths.narrow : widths.wide}
    >
      {data && shown.target ? (
        <PanelBody key={shown.key} {...props} target={shown.target} state={data} />
      ) : null}
    </Drawer>
  );
}

const demoNote = "In this demo, nothing outside this page changes.";

function PanelBody(
  props: PanelSectionProps & {
    target: PanelTarget;
    state: AccessState;
  },
) {
  const { target, state, onClose, onCancel, onTarget } = props;
  const { items, requests } = state;
  const { actor, canChange } = useActor();
  const showToast = useToast();
  const change = useAccessChangeMutation();
  const test = useConnectionTestMutation();
  const connecting = useRecentFailure();

  function make(one: AccessChange, done: string, then: () => void = onClose) {
    change.mutate(one, {
      onSuccess: () => {
        showToast({ body: `${done} ${demoNote}` });
        then();
      },
    });
  }
  const saving = { isSaving: change.isPending, error: refusalOf(change.error), onClose };
  const byId = (id: string | undefined) => items.find((item) => item.id === id);
  const missing = (
    <PanelLayout title="Not found" onClose={onClose}>
      <EmptyState title="That isn't here any more" />
    </PanelLayout>
  );

  if (target.type === "open") {
    const request = requests.find((one) => one.id === target.id);
    if (request) {
      return (
        <RequestPanel
          {...saving}
          request={request}
          canChange={canChange}
          canDecide={canDecideRequest(request, actor, new Date())}
          onDecide={(decision, note) =>
            make(
              { type: "decide", id: request.id, decision, note },
              decision === "approved" ? "Approved." : "Denied.",
            )
          }
        />
      );
    }
    const item = byId(target.id);
    if (!item) return missing;
    return (
      <ItemPanel
        {...saving}
        item={item}
        items={items}
        people={people}
        models={models}
        canChange={canChange}
        onOpen={(id) => onTarget({ type: "open", id })}
        onApprove={() => onTarget({ type: "approve", ids: [item.id] })}
        onStop={() => onTarget({ type: "stop", ids: [item.id] })}
        // A rejected agent never had an owner, so it's approved from the start.
        onUnblock={() =>
          onTarget(
            item.owner ? { type: "unblock", id: item.id } : { type: "approve", ids: [item.id] },
          )
        }
        onEditServer={() => onTarget({ type: "server", id: item.id })}
        onSaveGrants={(grants) =>
          make({ type: "set-grants", id: item.id, grants }, "Saved.", () => {})
        }
        onSaveOwner={(owner) =>
          make({ type: "set-owner", id: item.id, owner }, "Owner changed.", () => {})
        }
      />
    );
  }

  if (target.type === "unblock") {
    const item = byId(target.id);
    if (!item) return missing;
    return (
      <UnblockFlow
        {...saving}
        onCancel={onCancel}
        item={item}
        onConfirm={(note) =>
          make({ type: "unblock", id: item.id, note }, `${item.name} is approved again.`)
        }
      />
    );
  }

  if (target.type === "server") {
    const server = byId(target.id);
    if (target.id && !server) return missing;
    return (
      <ServerFlow
        server={server}
        people={people}
        countries={countries}
        dataKinds={dataKinds}
        dummy={dummyServer(items)}
        problems={Object.entries(connectionProblems).map(([value, { label }]) => ({
          value,
          label,
        }))}
        found={test.data}
        lostBy={(tools) =>
          [...grantsLost(items, target.id ?? "", tools)].map(([id, grants]) => ({
            agent: byId(id)?.name ?? id,
            tools: grantNames(grants),
          }))
        }
        isBusy={test.isPending || change.isPending}
        error={refusalOf(change.error ?? test.error)}
        hasJustFailed={connecting.hasFailed}
        onClose={onClose}
        onBack={() => {
          test.reset();
          change.reset();
        }}
        onConnect={(draft, problem) => {
          connecting.clear();
          test.mutate(
            { draft, editing: server?.id, pretend: problemOf(problem) },
            { onError: connecting.fail },
          );
        }}
        onSave={(draft, tools, keyReplaced) => {
          if (server) {
            make({ type: "edit-server", id: server.id, draft, tools, keyReplaced }, "Saved.");
            return;
          }
          const id = crypto.randomUUID();
          make({ type: "add-server", id, draft, tools }, `${draft.name.trim()} is added.`, () =>
            props.onServerAdded(id),
          );
        }}
      />
    );
  }

  const chosen = target.ids.map(byId).filter((item): item is AccessItem => item !== undefined);
  const [first] = chosen;
  if (!first) return missing;
  const subject = chosen.length === 1 ? `${first.name} is` : `${chosen.length} agents are`;
  if (target.type === "stop") {
    return (
      <StopFlow
        {...saving}
        onCancel={onCancel}
        items={chosen}
        allItems={items}
        onConfirm={(reason) =>
          make({ type: "stop", ids: target.ids, reason }, `${subject} blocked.`)
        }
      />
    );
  }
  return (
    <ApproveFlow
      {...saving}
      items={chosen}
      allItems={items}
      people={people}
      models={models}
      onApprove={(approval) =>
        make({ type: "approve", ids: target.ids, ...approval }, `${subject} approved.`)
      }
    />
  );
}

function problemOf(value: string | undefined): ConnectionProblem | undefined {
  return value !== undefined && value in connectionProblems
    ? (value as ConnectionProblem)
    : undefined;
}
