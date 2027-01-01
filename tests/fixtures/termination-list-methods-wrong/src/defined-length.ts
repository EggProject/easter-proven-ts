export function f(): number { const list = [1, 2]; for (const value of list) { Object.defineProperty(list, "length", { value: list.length + value }); } return list.length; }
