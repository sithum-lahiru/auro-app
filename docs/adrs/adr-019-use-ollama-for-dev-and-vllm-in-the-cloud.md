# ADR-019: Use Ollama for Dev and vLLM in the Cloud

## Status

Accepted

## Date

2026-10-30

## Decision

Developers run local models with Ollama. If a client needs self-hosted open-source models, those run on vLLM. This answers pack ADR 05.

Neither is on DAE or in the demo, which use Azure models in Canada East (ADR-020). We build no vLLM support until a client needs it.

## Rationale

Ollama is simple on a laptop, and it gives developers a model without Azure credentials. vLLM is built for serving at scale. The demo and MVP's approved models are all hosted, so vLLM work now would be wasted.

## Consequences

- Developers can work offline, at the cost of a model download.
- Local model behaviour differs from Azure's, so model-specific testing happens on DAE.
- Laptops need enough memory to run a model.
