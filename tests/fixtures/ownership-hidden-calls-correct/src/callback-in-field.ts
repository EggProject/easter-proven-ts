import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Entry {
  parts: Entry[] = [];
  join(other: Entry): void {
    other.parts.push(this);
  }
}
export function entry(): Entry {
  return new Entry();
}
class Timer {
  count: number = 0;
  readonly callback: () => void;
  other: () => void;
  constructor(callback: () => void) {
    this.callback = callback;
    this.other = callback;
  }
  fire(): number {
    this.callback();
    this.count += 1;
    this.other();
    this.count += 1;
    return this.count;
  }
}
export function run(callback: () => void): number {
  const timer = new Timer(callback);
  timer.fire();
  timer.other();
  timer.fire();
  return timer.count;
}
