export function address(request: Request): string {
  return request instanceof Request ? "request" : "impossible";
}

export function cellCount(cells: Uint8Array): string {
  return cells instanceof Uint8Array ? "cells" : "impossible";
}

export function settled(price: Promise<number>): string {
  return price instanceof Promise ? "promise" : "impossible";
}

export function failure(failed: Error): string {
  return failed instanceof Error ? "error" : "impossible";
}

export function page(location: URL): string {
  return location instanceof URL ? "address" : "impossible";
}

export function size(buffer: ArrayBuffer): string {
  return buffer instanceof ArrayBuffer ? "buffer" : "impossible";
}
