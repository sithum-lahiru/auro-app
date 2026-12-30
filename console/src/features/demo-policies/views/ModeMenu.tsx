import {
  DropdownMenu,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
} from "@astryxdesign/core/DropdownMenu";
import { modeLabels } from "../../../shared/services/demo/demo-service";
import { PolicyMode } from "../../../shared/services/demo/policy-types";
import { modeMeanings } from "../constants/choices";

export type ModeMenuProps = { mode: PolicyMode; onChange: (mode: PolicyMode) => void };

/** A button that says a policy's status, and opens the statuses it can have. */
export function ModeMenu({ mode, onChange }: ModeMenuProps) {
  return (
    <DropdownMenu
      button={{ label: `Status: ${modeLabels[mode]}`, children: modeLabels[mode], size: "sm" }}
      // It's at the panel's right edge, so its list opens towards the left.
      alignment="end"
      menuWidth={300}
    >
      <DropdownMenuRadioGroup
        label="Status"
        value={mode}
        onChange={(value) => {
          const picked = Object.values(PolicyMode).find((one) => one === value);
          if (picked && picked !== mode) onChange(picked);
        }}
      >
        {Object.values(PolicyMode).map((one) => (
          <DropdownMenuRadioItem
            key={one}
            value={one}
            label={modeLabels[one]}
            description={modeMeanings[one]}
          />
        ))}
      </DropdownMenuRadioGroup>
    </DropdownMenu>
  );
}
