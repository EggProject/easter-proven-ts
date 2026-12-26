import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

export function twoStored(first: () => void, second: () => void): number {
  const tasks: (() => void)[] = [];
  tasks.push(first);
  tasks.push(second);
  return tasks.length;
}

export class Emitter {
  private readonly handlers: ((text: string) => void)[] = [];
  on(handler: (text: string) => void): void {
    this.handlers.push(handler);
  }
  emit(text: string): void {
    for (const handler of this.handlers) {
      handler(text);
    }
  }
}

export function emitted(): void {
  const emitter = new Emitter();
  emitter.on((text: string): void => {
    console.log(text);
  });
  emitter.on((text: string): void => {
    console.log(text.length);
  });
  emitter.emit("a");
}

// The closest wrong program: the stored function changes an object that is
// still used.
export function storedChanges(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  const tasks: (() => void)[] = [];
  tasks.push((): void => {
    item.price = 0;
  });
  return item.price;
}
