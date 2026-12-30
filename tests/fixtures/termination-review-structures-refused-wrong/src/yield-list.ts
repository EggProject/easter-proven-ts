export interface Tree { value: number; childrenOf59: Tree[] }
function walk(tree: Tree): number { let sum = 0; for (const child of tree.childrenOf59) { sum = walk(child); } return sum + tree.value; }
const root: Tree = { value: 1, childrenOf59: [] };
function* lists(tree: Tree): Generator<Tree[], void, undefined> { yield tree.childrenOf59; }
export function run(): number { for (const list of lists(root)) { list.push(root); } return walk(root); }
