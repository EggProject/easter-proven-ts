export class Tree { left: Tree | undefined; *[Symbol.iterator](): Generator<number, void> { if (this.left !== undefined) { for (const one of this.left) { yield one; } } } }
