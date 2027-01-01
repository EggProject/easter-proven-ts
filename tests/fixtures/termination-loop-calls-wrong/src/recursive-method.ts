class Node1 {
  children: Node1[] = [];
  walk(): number {
    let n = 1;
    for (const child of this.children) {
      void child.children.length;
      this.grow(this);
    }
    return n;
  }
  grow(node: Node1): void {
    node.children.push(new Node1());
  }
}
export const probe = (): number => {
  const root = new Node1();
  root.children.push(new Node1());
  return root.walk();
};
