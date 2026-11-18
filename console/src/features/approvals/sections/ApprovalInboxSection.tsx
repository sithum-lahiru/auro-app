import { useEffect, useRef, useState } from "react";
import { EmptyState } from "../../../shared/components/layout/EmptyState";
import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Spinner } from "../../../shared/components/ui";
import { useMeQuery } from "../../../shared/hooks/use-me-query";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { isSessionEnded } from "../../../shared/services/query-client";
import { approvalStatusLabels } from "../constants/labels";
import { useApprovalsListQuery } from "../hooks/use-approvals-list-query";
import { useDecideApprovalMutation } from "../hooks/use-decide-approval-mutation";
import {
  ApprovalStatus,
  type ApprovalSummary,
  type DecisionChoice,
} from "../services/approval-types";
import { ApprovalTable } from "../views/ApprovalTable";
import { DecideDialog } from "../views/DecideDialog";

export type ApprovalInboxSectionProps = { status?: ApprovalStatus };

type Open = { approval: ApprovalSummary; choice: DecisionChoice; index: number };

export function ApprovalInboxSection({
  status = ApprovalStatus.pending,
}: ApprovalInboxSectionProps) {
  const query = useApprovalsListQuery({ status });
  const { data: me } = useMeQuery();
  const decide = useDecideApprovalMutation();
  // The open dialog and the note's unsaved text are temporary UI (ADR-017), not URL state.
  const [open, setOpen] = useState<Open | null>(null);
  const [note, setNote] = useState("");
  const listRef = useRef<HTMLDivElement>(null);
  const emptyTitleRef = useRef<HTMLHeadingElement>(null);
  // Set on a success, or on closing after a 409 or 404. The row has gone by then, so focus moves to the
  // row now at its index, or the last row, or the empty state's title.
  const focusAt = useRef<number | null>(null);
  // The last dialog's row and choice, so reopening it after Cancel keeps the note.
  const lastOpened = useRef<{ id: string; choice: DecisionChoice } | null>(null);

  useEffect(() => {
    const index = focusAt.current;
    if (open || index === null) return;
    // After React Aria's own focus restore, which runs on the next frame.
    const frame = requestAnimationFrame(() => {
      focusAt.current = null;
      const approves = listRef.current?.querySelectorAll<HTMLElement>('[data-decide="approve"]');
      const target = approves?.length ? approves[Math.min(index, approves.length - 1)] : undefined;
      (target ?? emptyTitleRef.current)?.focus();
    });
    return () => cancelAnimationFrame(frame);
  }, [open]);

  const canDecide =
    status === ApprovalStatus.pending &&
    (me?.roles.some((role) => role === "admin" || role === "approver") ?? false);

  const onDecide = (approval: ApprovalSummary, choice: DecisionChoice) => {
    const index = query.data?.findIndex((row) => row.id === approval.id) ?? 0;
    // The dialog is modal, so none is open when a row's button is pressed. A
    // refusal keeps the dialog, and with it the note.
    const last = lastOpened.current;
    if (last?.id !== approval.id || last.choice !== choice) setNote("");
    lastOpened.current = { id: approval.id, choice };
    decide.reset();
    setOpen({ approval, choice, index });
  };

  const dialog = open ? (
    <DecideDialog
      approval={open.approval}
      choice={open.choice}
      note={note}
      onNoteChange={setNote}
      // Held open while a decision is in flight, so its answer, or a refusal, has somewhere to show.
      onClose={() => {
        if (decide.isPending) return;
        // A 409 or 404 refreshes the list, which may drop the row, so focus moves as after a success.
        const code = decide.isError ? statusOf(decide.error) : undefined;
        if (code === 409 || code === 404) focusAt.current = open.index;
        setOpen(null);
      }}
      onConfirm={() =>
        decide.mutate(
          { approval: open.approval, choice: open.choice, note },
          {
            onSuccess: () => {
              focusAt.current = open.index;
              setNote("");
              setOpen(null);
            },
          },
        )
      }
      isPending={decide.isPending}
      sessionEnded={decide.isError && isSessionEnded(decide.error)}
      problem={
        decide.isError
          ? (problemOf(decide.error)?.title ?? "The decision didn't go through. Try again.")
          : undefined
      }
    />
  ) : null;

  return (
    <>
      {renderList()}
      {dialog}
    </>
  );

  function renderList() {
    if (query.isPending) {
      return <Spinner label="Loading approvals" className="self-center" />;
    }
    // A failed Load more or background refresh keeps the rows already loaded.
    if (query.isError && query.data === undefined) {
      return (
        <LoadProblem
          title={problemOf(query.error)?.title}
          denied={statusOf(query.error) === 403}
          onRetry={() => query.refetch()}
        />
      );
    }
    if (query.data.length === 0) {
      return status === ApprovalStatus.pending ? (
        <EmptyState
          title="No pending approvals"
          description="Nothing is waiting for an approver."
          titleRef={emptyTitleRef}
        />
      ) : (
        <EmptyState
          title={`No ${approvalStatusLabels[status].toLowerCase()} approvals`}
          description="None have this status yet."
        />
      );
    }
    return (
      <div ref={listRef} className="flex min-w-0 flex-col">
        <ApprovalTable
          approvals={query.data}
          status={status}
          onDecide={canDecide ? onDecide : undefined}
          hasMore={query.hasNextPage}
          isLoadingMore={query.isFetchingNextPage}
          onLoadMore={() => query.fetchNextPage()}
          loadMoreError={
            query.isFetchNextPageError
              ? (problemOf(query.error)?.title ?? "The next page didn't load.")
              : undefined
          }
        />
      </div>
    );
  }
}
