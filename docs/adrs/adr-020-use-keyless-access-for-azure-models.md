# ADR-020: Use Keyless Access for Azure Models

## Status

Accepted

## Date

2026-10-30

## Decision

Azure models need no stored key. On Azure, the gateway gets Entra tokens through managed or workload identity, with the Cognitive Services OpenAI User role.

- `disableLocalAuth` is set by policy, so API keys don't work at all.
- Key Vault holds keys only for providers without Entra auth.
- DAE runs outside Azure, so it uses an Entra client secret, held in Coolify.

### Approved models for personal information

| Model | Deployment |
|---|---|
| `gpt-4.1-mini` 2025-04-14, first choice | Standard, Canada East |
| `gpt-4o` 2024-11-20 | Standard, Canada East |

Only Standard deployments keep pay-per-token inference in Canada. Azure Policy denies Global and Data Zone SKUs on the client's resource, and the registry records each deployment's SKU and region. There is no Canadian Claude, so Claude and GPT-5.x are for non-personal data only.

## Overrides

- Pack ADR 13: Azure models have no key to store, and Key Vault covers other providers.
- Mockups: "Claude (Canada)" and "GPT-4.1 (Canada)" don't exist on pay-per-token.

## Rationale

A key that doesn't exist can't leak, and Entra roles show who has access. On Azure, the deployment type decides where a prompt is processed, not the region label.

## Consequences

- There are no model keys to rotate on Azure.
- DAE tests a different auth path from the demo, so managed identity is proven on UAT.
- Canada East is our only pay-per-token option in Canada, so quota is a risk. Resident tokens cost about 21% more.
- Only two chat models are approved for personal information.
- Clients handling personal information should apply for modified abuse monitoring.
- We never claim Azure OpenAI is "Protected B approved".
