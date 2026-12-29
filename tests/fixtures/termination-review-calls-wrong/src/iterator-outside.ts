export class Tree { left: Tree | undefined; *[Symbol.iterator](): Generator<number, void> { if (this.left !== undefined) { yield* this.left; } } }
