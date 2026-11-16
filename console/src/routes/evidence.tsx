import { createFileRoute } from "@tanstack/react-router";
import { EvidenceScreen } from "../features/evidence";

export const Route = createFileRoute("/evidence")({
  component: EvidenceScreen,
});
