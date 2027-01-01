const all: { price: number }[] = [{ price: 1 }];
export function table(): void { console.log(all[0]); }
export class Node1 { public children: Node1[] = []; public grow(node: Node1): void { node.children.push(new Node1()); } }
export function start(): number { const root: Node1 = new Node1(); root.grow(new Node1()); return root.children.length; }
