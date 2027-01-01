export function f(node: Element): string[] {
  return Array.from(node.querySelectorAll("li"), (child: Element): string => child.textContent);
}
