interface Fixed { readonly children: readonly Fixed[] }
export function f(tree: Fixed): number { const queue: Fixed[] = [tree]; for (const node of queue) { queue.push(...node.children); } return queue.length; }
