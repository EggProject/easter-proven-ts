import type { PositiveNumber } from "@easter-proven-ts/types";

enum Permission {
  Read = 1,
  Write = 2,
}

export function described(permission: Permission): number {
  return permission === Permission.Read ? 1 : 2;
}

export function both(): number {
  return described(Permission.Read | Permission.Write);
}

export function withoutReceiver(this: void, count: number): number {
  return count;
}

export function asMethod(): number {
  const tools = { withoutReceiver };
  return tools.withoutReceiver(1);
}

export class Item {
  readonly id: number = 1;
  readonly price: PositiveNumber = 2;
  total(): number {
    return this.id;
  }
}

export function rest({ id, ...others }: Item): number {
  return id === others.price ? 1 : 2;
}

interface _readonlyThing {
  size: PositiveNumber;
}

export function sizeOf(thing: _readonlyThing): PositiveNumber {
  return thing.size;
}

export function opened({ url }: { url?: URL }): string {
  return url === undefined ? "none" : "one";
}

export function flagsOf(value: RegExp): string {
  return value.flags;
}
