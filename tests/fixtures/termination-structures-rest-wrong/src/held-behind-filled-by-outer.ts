interface Tree { readonly value: number; children: Tree[] }
const held: Tree[][] = [];
function walk(tree: Tree): number { let sum = 1; for (const child of tree.children.slice()) { sum += walk(child); } return sum; }
export function run(): number { const kids: Tree[] = []; const root: Tree = { value: 1, children: kids }; held.push(kids); const back = held[0]; if (back !== undefined) { back.push(root); } return walk(root); }
