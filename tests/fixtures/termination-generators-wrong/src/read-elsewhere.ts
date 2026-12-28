import { other } from "./read-inside";
import * as inside from "./read-inside";

export function readsAnImport(): void {
  const all: number[] = [1];
  for (const value of other(all)) {
    all.push(value);
  }
}

export function readsThroughTheNamespace(): void {
  const all: number[] = [1];
  for (const value of inside["other"](all)) {
    all.push(value);
  }
}
