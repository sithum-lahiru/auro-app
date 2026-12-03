// The mockup's info banner, drawn with the info tokens since no primitive has
// an info tone, and without its icon (deviations.md). It goes when the
// Microsoft screen replaces this page.
export function CopilotChatNote() {
  return (
    <div className="flex flex-col gap-0.5 rounded-panel bg-info-soft px-4.5 py-3 text-sm">
      <p className="font-semibold text-info-text">
        Plain Copilot chat has no third-party blocking hook
      </p>
      <p className="text-ink">
        There, control is Purview rules that Type B configures and Auro checks. Copilot Studio
        agents are decided live.
      </p>
    </div>
  );
}
