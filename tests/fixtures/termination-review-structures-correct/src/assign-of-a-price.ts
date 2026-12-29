// Object.assign and Reflect.set write a number that no walk follows.
interface Tree { value: number; children: Tree[] }
interface Item { price: number }
export function walk(node: Tree): number {
  return node.children.reduce((sum: number, child: Tree): number => sum + walk(child), 1);
}
export function valuesOf(roots: Tree[]): number[] {
  const found: number[] = [];
  roots.forEach(function visit(node: Tree): void {
    found.push(node.value);
    node.children.forEach(visit);
  });
  return found;
}
export function lowered(item: Item): void {
  Object.assign(item, { price: 1 });
  const pair: readonly [{ price: number }, { price: number }] = [item, { price: 2 }];
  Object.assign(...pair);
}
