interface Fixed { readonly children: readonly Fixed[] }
export function f(tree: Fixed): number { const queue: Fixed[] = [tree]; for (let i = 0; i < queue.length; i++) { const node = queue[i]; if (node === undefined) { return 1; } queue.push(...node.children); } return queue.length; }
