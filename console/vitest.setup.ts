import "@testing-library/jest-dom/vitest";
import { cleanup, configure } from "@testing-library/react";
import { afterEach } from "vitest";

// Vitest runs without globals, so Testing Library's automatic cleanup never
// registers; unmount between tests here instead.
afterEach(cleanup);

// Routes are code split, so the first test in a file to open one loads its
// chunk. On a busy CI runner that takes more than findBy's default 1 s (the
// first /decisions test took 1.6 s on #492). Passing tests don't wait longer.
configure({ asyncUtilTimeout: 5000 });
