interface Folder { size: number; folders: Record<string, Folder> }
function walk(folder: Folder): number { let sum = folder.size; for (const inner of Object.values(folder.folders)) { sum = walk(inner); } return sum; }
const root: Folder = { size: 1, folders: {} };
function put(key: string): void { root.folders[key] = root; }
export function run(): number { put("a"); return walk(root); }
