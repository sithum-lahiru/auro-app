import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { library } from "../../../shared/services/demo/policy-library";
import { EffectList } from "./EffectList";

const settings = { tool: "", group: "", wait: "", country: "Canada" };
const rulesOf = (id: string) => library.find((one) => one.id === id)?.rules(settings) ?? [];
const nothing = "Nothing agents may do today would change.";

describe("EffectList", () => {
  it("names the rules it can't tell, so it never claims they change nothing", () => {
    render(<EffectList effects={[]} rules={rulesOf("approved-models")} />);
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
    expect(screen.getByRole("listitem")).toHaveTextContent(/^A model is used only while/);
  });

  it("says nothing changes when it can tell every rule", () => {
    render(<EffectList effects={[]} rules={rulesOf("card-data")} />);
    expect(screen.getByText(nothing)).toBeInTheDocument();
    expect(screen.queryByRole("list")).not.toBeInTheDocument();
  });

  it("doesn't say so when it can tell none", () => {
    const [first] = rulesOf("privacy-act-starter");
    render(<EffectList effects={[]} rules={first ? [first] : []} />);
    expect(screen.queryByText(nothing)).not.toBeInTheDocument();
  });
});
