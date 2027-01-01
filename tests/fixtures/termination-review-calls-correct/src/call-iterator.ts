function sizeOf(this: Bag): number { return this.count; }
export class Bag { count: number = 2; *[Symbol.iterator](): Generator<number, void> { yield sizeOf.call(this); } }
