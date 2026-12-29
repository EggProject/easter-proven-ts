// A missing element puts a missing element into the stack again, so the loop never ends.
interface Trie { readonly left: Trie | undefined }
export function run(root: Trie): number {
  const stack: (Trie | undefined)[] = [root];
  while (stack.length > 0) {
    const node = stack.pop();
    stack.push(node?.left);
  }
  return 1;
}
