import "@astryxdesign/core/astryx.css";
import { LayerProvider } from "@astryxdesign/core/Layer";
import { Theme } from "@astryxdesign/core/theme";
import type { PropsWithChildren } from "react";
import { auroTheme } from "./auro-theme";

/** Everything Astryx draws sits inside this, so the rest of the console keeps its own look. */
export function AccessTheme({ children }: PropsWithChildren) {
  return (
    <Theme theme={auroTheme} mode="light">
      <LayerProvider>{children}</LayerProvider>
    </Theme>
  );
}
