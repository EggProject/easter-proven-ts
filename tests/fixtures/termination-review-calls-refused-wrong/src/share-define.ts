interface Box { list: number[] }
const key: string = String("list");
export function run(): number { const list: number[] = [1, 2]; const box: Box = { list: [] }; Object.defineProperty(box, "list", { value: list }); for (const one of list) { box.list.push(one); } return list.length; }
