interface Folder { size: number; folders: Record<string, Folder> }
function walk(folder: Folder): number { let sum = folder.size; for (const inner of Object.values(folder.folders)) { sum = walk(inner); } return sum; }
const list: Folder[] = [];
const root: Folder = { size: 1, folders: list as object as Record<string, Folder> };
export function run(): number { list.push(root); return walk(root); }
