import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
declare const logger: { info(given: unknown): void };
class Logged {
  logged(item: Item): number {
    return item.price;
  }
}
export function throughLogged(): PositiveOrZeroNumber {
  const reader = new Logged();
  const item: Item = { price: 5 };
  logger.info(reader);
  const price = reader.logged(item);
  return item.price - 5;
}
declare class Outside {
  constructor(given: unknown);
}
class Made {
  made(item: Item): number {
    return item.price;
  }
}
export function throughMade(): PositiveOrZeroNumber {
  const reader = new Made();
  const item: Item = { price: 5 };
  const outside = new Outside(reader);
  const price = reader.made(item);
  return item.price - 5;
}
declare function tag(texts: TemplateStringsArray, given: unknown): void;
class Tagged {
  tagged(item: Item): number {
    return item.price;
  }
}
export function throughTagged(): PositiveOrZeroNumber {
  const reader = new Tagged();
  const item: Item = { price: 5 };
  tag`${reader}`;
  const price = reader.tagged(item);
  return item.price - 5;
}
declare const perhaps: ((given: unknown) => void) | undefined;
class Optional {
  optional(item: Item): number {
    return item.price;
  }
}
export function throughOptional(): PositiveOrZeroNumber {
  const reader = new Optional();
  const item: Item = { price: 5 };
  perhaps?.(reader);
  const price = reader.optional(item);
  return item.price - 5;
}
declare function patch(given: unknown): void;
class Called {
  called(item: Item): number {
    return item.price;
  }
}
export function throughCalled(): PositiveOrZeroNumber {
  const reader = new Called();
  const item: Item = { price: 5 };
  patch.call(undefined, reader);
  const price = reader.called(item);
  return item.price - 5;
}
declare const shared: { reader: unknown };
class Written {
  written(item: Item): number {
    return item.price;
  }
}
export function throughWritten(): PositiveOrZeroNumber {
  const reader = new Written();
  const item: Item = { price: 5 };
  shared.reader = reader;
  const price = reader.written(item);
  return item.price - 5;
}
class Global {
  global(item: Item): number {
    return item.price;
  }
}
export function throughGlobal(): PositiveOrZeroNumber {
  const reader = new Global();
  const item: Item = { price: 5 };
  (globalThis as unknown as { reader: unknown }).reader = reader;
  const price = reader.global(item);
  return item.price - 5;
}
declare const queue: unknown[];
class Pushed {
  pushed(item: Item): number {
    return item.price;
  }
}
export function throughPushed(): PositiveOrZeroNumber {
  const reader = new Pushed();
  const item: Item = { price: 5 };
  queue.push(reader);
  const price = reader.pushed(item);
  return item.price - 5;
}
declare const target: object;
class Assigned {
  assigned(item: Item): number {
    return item.price;
  }
}
export function throughAssigned(): PositiveOrZeroNumber {
  const reader = new Assigned();
  const item: Item = { price: 5 };
  Object.assign(target, { reader });
  const price = reader.assigned(item);
  return item.price - 5;
}
