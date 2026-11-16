// The contract's types, values and URL the evidence feature uses, re-exported so
// Views name them without importing the generated client (ADR-017).
export { getEvidencePacksDownloadUrl as packFileUrl } from "../../../shared/api/client";
export type { EvidencePack } from "../../../shared/api/model";
export { EvidencePackStatus } from "../../../shared/api/model";
