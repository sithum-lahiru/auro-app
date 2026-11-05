import { defineConfig } from "orval";

// Orval (ADR-014): the typed client, its models and MSW mocks from the API
// contract. Everything under src/shared/api is generated and never edited;
// services and hooks are the only importers (ADR-017).
export default defineConfig({
  auro: {
    input: {
      target: "../api/openapi/openapi.yaml",
    },
    output: {
      target: "src/shared/api/client/index.ts",
      schemas: "src/shared/api/model",
      client: "react-query",
      httpClient: "fetch",
      mock: {
        generators: [{ type: "msw" }],
        // Beside model/ and client/, as ADR-017 lays out shared/api.
        path: "src/shared/api/mocks",
      },
      // Without this, a 401 comes back as data and Query sees a success. With
      // it, any status that isn't ok throws, so the console can react to it.
      override: {
        fetch: { forceSuccessResponse: true },
        // Every list takes cursor (ADR-030), so each also gets use<Op>Infinite.
        // GETs keep their query hooks and other methods their mutations.
        query: { useInfinite: true, useInfiniteQueryParam: "cursor" },
      },
      clean: true,
    },
  },
});
