import { useToast } from "@astryxdesign/core/Toast";
import { useDemoMutation } from "../../../shared/hooks/use-demo-query";
import type { DemoPack } from "../../../shared/services/demo/trail-types";
import { packText } from "../../../shared/utils/pack-label";
import { saveBlob } from "../../../shared/utils/save-file";

/** Saves a file from a pack, and puts it in Audit Trail. */
export function useDownloadPack() {
  const toast = useToast();
  const log = useDemoMutation((service, { pack, name }: { pack: DemoPack; name: string }, who) =>
    service.log({
      who,
      did: "Downloaded an evidence pack",
      on: packText(pack),
      why: `File: ${name}`,
      link: { to: "pack", id: pack.id },
    }),
  );
  return (
    pack: DemoPack,
    { name, bytes, type }: { name: string; bytes: Uint8Array<ArrayBuffer>; type: string },
  ) => {
    saveBlob(name, new Blob([bytes], { type }));
    log.mutate({ pack, name });
    toast({ body: `Downloaded ${name}.` });
  };
}
