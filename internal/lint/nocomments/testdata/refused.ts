import { run } from "./run";

// explains the next line
const url = "http://example.test/a"; // trailing note

/* a block comment */
const pattern = /\/\//g;

/**
 * Adds one.
 * @deprecated use addTwo
 */
export function addOne(n: number): number {
  return n + 1;
}

/** @deprecated */
export const old = 1;

// @ts-ignore
run(`template // ${url /* inside an expression */} still text`);
