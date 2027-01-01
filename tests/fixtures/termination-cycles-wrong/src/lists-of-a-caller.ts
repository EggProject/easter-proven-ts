// Recursions that put an object into a list which a caller can also give as a part of the value. The push closes a cycle after the check for a cycle has run.

export interface Tree { readonly children: readonly Tree[] }
export interface Basket { readonly trees: Tree[] }

function note(tree: Tree, basket: Basket): void { basket.trees.push(tree); }

export function notesOnTheWay(tree: Tree, basket: Basket): number {
  note(tree, basket);
  const first = tree.children[0];
  return first === undefined ? 1 : notesOnTheWay(first, basket); // CP200
}

export const noted: Tree[] = [];
export function notesInAnExportedList(tree: Tree): number {
  noted.push(tree);
  const first = tree.children[0];
  return first === undefined ? 1 : notesInAnExportedList(first); // CP200
}

function countParts(tree: Tree): number {
  let total = 1;
  for (const child of tree.children) { total = total + countParts(child); } // CP200: notesBefore can close a cycle in front of it
  return total;
}
export function notesBefore(tree: Tree, found: Tree[]): number {
  found.push(tree);
  return countParts(tree);
}
