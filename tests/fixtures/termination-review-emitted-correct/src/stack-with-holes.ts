// Elements that do not exist are rounds that no part of the tree stands for.
interface Trie { readonly children: readonly (Trie | undefined)[] }
export function popped(root: Trie): number {
  const stack: (Trie | undefined)[] = [root, undefined, undefined];
  let count = 0;
  while (stack.length > 0) {
    const node = stack.pop()
    if (node !== undefined) { count = count + 1; for (let place = 0; place < 4; place++) { stack.push(node.children[place]); } }
  }
  return count;
}
export function spread(root: Trie): number {
  const stack: (Trie | undefined)[] = [root];
  let count = 0;
  while (stack.length > 0) {
    const other = 1, node = stack.pop();
    if (node !== undefined) { count = count + other; stack.push(...node.children); }
  }
  return count;
}
export function stepped(root: Trie): number {
  const stack: Trie[] = [root];
  let count = 0;
  for (let node = stack.pop(); node !== undefined; node = stack.pop()) {
    { const node = 1; count = count + node; }
    stack.push(...node.children.filter((child: Trie | undefined): child is Trie => child !== undefined));
  }
  return count;
}
export default { popped, spread, stepped };
