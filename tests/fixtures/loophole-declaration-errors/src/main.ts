// The wrong variance annotation of Cell lets null into a function that takes a string.
import type { Cell } from "./ignored";
import type { Cell as LibraryCheckCell } from "./library-check";
import type { Cell as UncheckedCell } from "./unchecked";

export function show(item: string): string {
  return item;
}

export function run(): void {
  const narrow: Cell<string> = {
    put: (item: string): void => {
      show(item);
    },
  };
  const wide: Cell<string | null> = narrow;
  wide.put(null);
}

export function runUnchecked(cell: UncheckedCell<string>, other: LibraryCheckCell<string>): void {
  const wide: UncheckedCell<string | null> = cell;
  wide.put(null);
  const otherWide: LibraryCheckCell<string | null> = other;
  otherWide.put(null);
}
