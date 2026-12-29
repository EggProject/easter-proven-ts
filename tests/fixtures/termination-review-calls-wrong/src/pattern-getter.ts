export class Item {
  parent: Item | undefined;
  get depth(): number { if (this.parent === undefined) { return 0; } const { depth } = this.parent; return depth + 1; }
}
