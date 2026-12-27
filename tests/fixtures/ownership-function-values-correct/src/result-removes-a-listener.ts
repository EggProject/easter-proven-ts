import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export class Emitter {
  private readonly listeners: Set<() => void> = new Set();
  on(listener: () => void): () => void {
    this.listeners.add(listener);
    return (): void => {
      this.listeners.delete(listener);
    };
  }
  emit(): void {
    for (const listener of this.listeners) {
      listener();
    }
  }
}
export function once(emitter: Emitter, listener: () => void): void {
  const remove = emitter.on(listener);
  emitter.emit();
  remove();
}
