import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Entry {
  name: string;
}
const names: readonly string[] = ["first"];
class Shelf {
  readonly entries: Entry[] = [];
  readonly names: string[] = [...names];
  readonly count: number = this.names.length;
  readonly found: Map<string, Entry> = new Map(
    this.names.map((name: string): [string, Entry] => [name, { name }]),
  );
  readonly label: string = this.describe();
  readonly later: () => string = (): string => this.describe();
  readonly controller: AbortController = new AbortController();
  readonly signal: AbortSignal = this.controller.signal;
  private describe(): string {
    return this.names.join();
  }
}
export function shelf(): Shelf {
  return new Shelf();
}
