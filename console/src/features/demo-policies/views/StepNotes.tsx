import { Banner } from "@astryxdesign/core/Banner";

export type StepNote = { status: "info" | "warning"; title: string; description?: string };

/** What to know before going on, across the foot of a step, so it doesn't move the choices. */
export function StepNotes({ notes }: { notes: StepNote[] }) {
  if (notes.length === 0) return null;
  return (
    // Out by the step's own padding, and past the width its text keeps to.
    <div className="-mx-6 mt-auto -mb-6 max-w-none!">
      {notes.map((note) => (
        <Banner key={note.title} container="section" {...note} />
      ))}
    </div>
  );
}
