interface Tree { parts: Tree[] }
class Map { public get(_key: unknown): number { return 1; } public set(_key: unknown, _value: unknown): void { return; } }
void new Map();
function walk(t: Tree): number { let n = 1; for (const c of t.parts) { n = walk(c); } return n; }
export function run(t: Tree): number { return walk(t); }
export default { run };
