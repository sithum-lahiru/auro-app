import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { TextArea } from "./TextArea";

function Note() {
  const [value, setValue] = useState("");
  return (
    <TextArea
      label="Note"
      description="Up to 500 characters."
      value={value}
      onChange={setValue}
      maxLength={500}
    />
  );
}

describe("TextArea", () => {
  it("is named by its label and described by its description", () => {
    render(<Note />);

    const field = screen.getByRole("textbox", { name: "Note" });
    expect(field).toHaveAccessibleDescription("Up to 500 characters.");
  });

  it("counts what's typed, and holds no more than maxLength", async () => {
    const user = userEvent.setup();
    render(<Note />);
    const field = screen.getByRole("textbox", { name: "Note" });

    await user.type(field, "Add the case number first.");
    expect(screen.getByText("26 of 500")).toBeInTheDocument();

    await user.clear(field);
    await user.click(field);
    await user.paste("x".repeat(501));
    expect(field).toHaveValue("x".repeat(500));
    expect(screen.getByText("500 of 500")).toBeInTheDocument();
  });

  it("keeps the count out of any live region", async () => {
    render(<Note />);

    const count = screen.getByText("0 of 500");
    expect(count.closest("[aria-live]")).toBeNull();
    expect(screen.getByRole("textbox")).not.toHaveAccessibleDescription(/of 500/);
  });

  it("borders the field in the control line, at 3:1", () => {
    render(<Note />);

    expect(screen.getByRole("textbox")).toHaveClass("border-control-line");
  });

  // "typing in a read-only field"
  it("takes focus but ignores typing when read-only", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <TextArea label="Note" value="Add the case number first." onChange={onChange} isReadOnly />,
    );
    const field = screen.getByRole("textbox", { name: "Note" });

    await user.click(field);
    await user.keyboard(" Ref 4471.");

    expect(field).toHaveFocus();
    expect(field).toHaveValue("Add the case number first.");
    expect(onChange).not.toHaveBeenCalled();
  });
});
