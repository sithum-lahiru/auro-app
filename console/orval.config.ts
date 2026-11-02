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
      },
      clean: true,
    },
  },
});
