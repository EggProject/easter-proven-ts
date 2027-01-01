export function f(node: Element): string[] {
  return [...node.querySelectorAll("li")].map((child: Element): string => child.textContent);
}
