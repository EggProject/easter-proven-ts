// Most elements of the stack do not exist: the rounds for them count for nothing.
interface Trie { readonly children: readonly (Trie | undefined)[] }
export function nodes(root: Trie): number {
  const stack: (Trie | undefined)[] = [root];
  let count = 0;
  while (stack.length > 0) {
    const node = stack.pop();
    if (node !== undefined) {
      count = count + 1;
      for (let letter = 0; letter < 26; letter++) { stack.push(node.children[letter]); }
    }
  }
  return count;
}
export default { nodes };
