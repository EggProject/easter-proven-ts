export function strip(node: Element): void {
  for (const attribute of [...node.attributes]) {
    node.removeAttribute(attribute.name);
  }
}
