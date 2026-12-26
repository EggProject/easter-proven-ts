// No function of the library has this name, so nothing is replaced.
declare global {
  var shopCache: Map<string, number> | undefined;
}

export function start(): void {
  globalThis.shopCache = new Map<string, number>();
}

export function count(start: number): number {
  let last = 0;
  for (let index = 0; index < Math.min(start, 10); index++) {
    last = index;
  }
  return last;
}
