export function run(): number { const list: number[] = [1, 2, 3]; const other: number[] = (Array.of(list)[0] ?? []); for (const one of list) { other.push(one); } return other.length; }
