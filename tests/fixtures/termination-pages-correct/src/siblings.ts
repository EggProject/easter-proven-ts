export function f(node: Element): void {
  let current = node.nextElementSibling;
  while (current !== null) {
    console.log(current.tagName);
    current = current.nextElementSibling;
  }
}
