import type { DeclaredItem, DeclaredTree } from "../declared/item";

export function declared(): DeclaredItem {
  return { price: 1 };
}

export function declaredWrong(): DeclaredItem {
  return { price: -1 };
}

export function treeWrong(): DeclaredTree {
  return { price: 1, children: [{ price: -1, children: [] }] };
}
