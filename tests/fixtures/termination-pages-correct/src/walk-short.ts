export const badge = (node: Element): void =>
  node.childNodes.forEach((child: Node): void => {
    if (child instanceof Element) {
      child.append(document.createTextNode("!"));
      badge(child);
    }
  });
