interface Folder { readonly size: number; readonly folders: Readonly<Record<string, Folder>> }
function walk(folder: Folder): number { let sum = folder.size; for (const inner of Object.values(folder.folders)) { sum = walk(inner); } return sum; }
export function run(): number { return walk({ size: 0, folders: { a: { size: 2, folders: {} }, b: { size: 4, folders: {} } } }); }
