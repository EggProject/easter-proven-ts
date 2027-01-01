interface Folder { readonly size: number; readonly folders: Record<string, Folder> }
function walk(folder: Folder): number { let sum = folder.size; for (const inner of Object.values(folder.folders)) { sum = walk({ size: inner.size, folders: folder.folders }); } return sum; }
const root: Folder = { size: 1, folders: { a: { size: 2, folders: {} } } };
export function run(): number {  return walk(root); }
