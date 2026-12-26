#!/usr/bin/env node
// Copyright 2026 The atlas Authors
// SPDX-License-Identifier: Apache-2.0

/// <reference types="node" />
import { run } from "./run";

const url = "http://example.test/a";
const pattern = /\/\/[/]/g;
const text = `// ${url} // ${pattern.source}`;

/** @deprecated use run directly */
export function start(): void {
  // eslint-disable-next-line no-console
  console.log(text);
  /* eslint-enable */
  // @ts-expect-error the callee takes no argument
  run(1);
  // prettier-ignore
  const grid = [1,0,
                0,1];
  // biome-ignore lint/suspicious/noExplicitAny: fixture
  run(grid);
}
//# sourceMappingURL=allowed.js.map
