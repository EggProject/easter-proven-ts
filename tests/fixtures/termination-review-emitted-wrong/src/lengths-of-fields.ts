import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";
class Own extends Object { public length: number = -1; }
function own(): readonly number[] { return new Own() as unknown as readonly number[]; }
export class Private { private items: readonly number[] = []; public set(): void { this.items = own(); } public get size(): PositiveOrZeroInteger { return this.items.length; } }
export class Asserted { private readonly items: readonly number[] = 5 as unknown as readonly number[]; public get size(): PositiveOrZeroInteger { return this.items.length; } }
export class Public { public items: readonly number[] = []; public get size(): PositiveOrZeroInteger { return this.items.length; } }
class Base { public readonly items: readonly number[] = []; public get size(): PositiveOrZeroInteger { return this.items.length; } }
class Sub extends Base { public override readonly items: readonly number[] = own(); }
export const sub = (): number => new Sub().size;
export class ByKey { private items: readonly number[] = []; public set(): void { this["items"] = own(); } public get size(): PositiveOrZeroInteger { return this.items.length; } }
export class Pattern { private items: readonly number[] = []; public set(): void { [this.items] = [own()]; } public get size(): PositiveOrZeroInteger { return this.items.length; } }
export class Assigned { private items: readonly number[] = []; public set(): void { Object.assign(this, { items: own() }); } public get size(): PositiveOrZeroInteger { return this.items.length; } }
