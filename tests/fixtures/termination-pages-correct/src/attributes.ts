export function copy(from: Element, to: Element): void {
  for (const attribute of from.attributes) {
    to.setAttribute(attribute.name, attribute.value);
  }
}
