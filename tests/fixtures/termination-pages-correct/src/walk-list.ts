export function titles(node: Element): string[] {
  return [node.tagName, ...[...node.children].flatMap((child: Element): string[] => titles(child))];
}
