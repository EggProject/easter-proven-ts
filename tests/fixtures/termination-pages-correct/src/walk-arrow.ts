const hide = (node: HTMLElement): void => {
  node.hidden = true;
  for (const child of node.querySelectorAll<HTMLElement>(":scope > *")) {
    hide(child);
  }
};
export function hideAll(): void {
  hide(document.body);
}
