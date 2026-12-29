const name = "depth";
export class Item {
  parent: Item | undefined;
  get depth(): number { if (this.parent === undefined) { return 0; } return this.parent[name] + 1; }
}
