import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Sunrise } from "./Sunrise";

const circles = (requests: number, agents: number) => {
  const { container } = render(<Sunrise requests={requests} agents={agents} />);
  const radii = [...container.querySelectorAll("circle")].map((one) =>
    Number(one.getAttribute("r")),
  );
  return { rings: radii.slice(0, -1), sun: radii.at(-1) ?? 0 };
};

describe("Sunrise", () => {
  it("draws a ring for each agent, around a sun that grows with the requests", () => {
    const { rings, sun } = circles(1, 8);
    expect(rings).toHaveLength(8);
    expect(Math.min(...rings)).toBeGreaterThan(sun);
    expect(circles(3, 8).sun).toBeGreaterThan(sun);
  });

  it("stops growing before it fills the strip", () => {
    expect(circles(0, 200).rings).toHaveLength(14);
    expect(circles(200, 0).sun).toBe(circles(6, 0).sun);
  });
});
