// Both objects of the class are one.
export class Node2 {
  public children: unknown[] = [];
  public take(other: Node2): void {
    for (const child of other.children) {
      this.children.push(child);
    }
  }
}
export function run(): void {
  const node = new Node2();
  node.children.push(1);
  node.take(node);
}
