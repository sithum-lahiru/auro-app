import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { LoadProblem } from "./LoadProblem";

describe("LoadProblem", () => {
  it.each([
    { state: "denied", denied: true, notFound: false },
    { state: "not found", denied: false, notFound: true },
    { state: "error", denied: false, notFound: false },
  ])("draws no panel of its own in its $state state when bare", ({ denied, notFound }) => {
    const { container } = render(
      <LoadProblem denied={denied} notFound={notFound} onRetry={() => {}} variant="bare" />,
    );

    expect(container.firstElementChild).not.toHaveClass("border");
  });
});
