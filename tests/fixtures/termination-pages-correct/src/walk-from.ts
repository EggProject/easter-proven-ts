export function size(node: Element): number {
  return Array.from(node.children).reduce(
    (sum: number, child: Element): number => sum + size(child),
    1,
  );
}
