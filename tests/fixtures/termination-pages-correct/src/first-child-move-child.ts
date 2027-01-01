export function f(node: Element): DocumentFragment {
  const target = document.createDocumentFragment();
  while (node.firstChild) {
    target.appendChild(node.firstChild);
  }
  return target;
}
