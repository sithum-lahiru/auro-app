/** More than these reach past the strip's ends. The buttons have the exact counts. */
const mostRequests = 6;
const mostRings = 14;
/** The sun's radius with nothing in it, and what each request and each agent adds. */
const core = 30;
const requestStep = 6;
const ringStep = 19;

/**
 * What's waiting, as a sun coming up: the sun is the requests, and each ring around it
 * an agent to review. The button for either lights its part under the mouse or the
 * keyboard. The buttons say all of it, so a screen reader skips this.
 */
export function Sunrise({ requests, agents }: { requests: number; agents: number }) {
  const sun = core + Math.min(requests, mostRequests) * requestStep;
  const count = Math.min(agents, mostRings);
  // The widest first, so each one inside adds to the light.
  const rings = Array.from({ length: count }, (_, index) => sun + (count - index) * ringStep);
  return (
    <div aria-hidden="true" className="absolute inset-0 -z-10 overflow-hidden rounded-panel">
      {/* No size of its own: everything is drawn around one point on the horizon, which is
          between the title and the buttons, or beside them in a narrow window. */}
      <svg
        width="1"
        height="1"
        className="absolute bottom-0 left-[86%] overflow-visible motion-safe:animate-sunrise @2xl:left-[42%]"
        aria-hidden="true"
      >
        {rings.map((radius) => (
          <circle
            key={radius}
            r={radius}
            className="fill-copper-50/14 stroke-copper-50/80 transition-colors duration-300 group-has-[[data-lights=agents]:is(:hover,:focus-visible)]/waiting:fill-copper-50/40 group-has-[[data-lights=agents]:is(:hover,:focus-visible)]/waiting:stroke-copper-500"
          />
        ))}
        <circle
          r={sun}
          className={`transition-[scale] duration-300 group-has-[[data-lights=requests]:is(:hover,:focus-visible)]/waiting:scale-120 ${
            requests > 0 ? "fill-copper-500" : "fill-none stroke-brand"
          }`}
        />
      </svg>
    </div>
  );
}
