export function walk(node: Element): void {
  if (node.nextElementSibling !== null) {
    walk(node.nextElementSibling);
  }
  if (node.previousElementSibling !== null) {
    walk(node.previousElementSibling);
  }
}
