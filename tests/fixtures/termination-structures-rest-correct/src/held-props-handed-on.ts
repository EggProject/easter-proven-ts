interface Tree { readonly value: number; readonly children: readonly Tree[] }
interface Props { readonly tree: Tree }
function part({ tree }: Props): number { return all({ trees: tree.children }) + tree.value; }
function all({ trees }: { readonly trees: readonly Tree[] }): number { let sum = 0; for (const tree of trees) { sum += part({ tree }); } return sum; }
export function run(): number { return part({ tree: { value: 1, children: [{ value: 2, children: [{ value: 3, children: [] }] }, { value: 4, children: [] }] } }); }
