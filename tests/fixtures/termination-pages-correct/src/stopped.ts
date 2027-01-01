// The build cannot show that these walks end, because the nodes that they add are walked too. The emitted
// code counts the rounds, the steps and the calls of the page, and stops them.
export function fill(node: Element): void {
  node.append(node.cloneNode(false));
  for (const child of [...node.children]) {
    fill(child);
  }
}

export function putBack(node: Element): void {
  while (node.firstChild !== null) {
    const child = node.firstChild;
    node.removeChild(child);
    node.append(child);
  }
}

export function copyAll(node: Element): number {
  let copies = 0;
  for (const child of [...node.children]) {
    node.append(child.cloneNode(false));
    copies += 1;
  }
  return copies;
}

export function depth(node: Element): number {
  let deepest = 0;
  for (const child of node.children) {
    deepest = Math.max(deepest, depth(child));
  }
  return deepest + 1;
}

// A page calls such a listener before its next task, and each call asks for the next one.
export function refill(host: HTMLElement, slot: HTMLSlotElement): void {
  slot.addEventListener("slotchange", (): void => {
    host.append("a");
  });
}
