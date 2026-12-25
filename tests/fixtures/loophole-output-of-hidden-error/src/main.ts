// TypeScript hides both errors of this project, so it would write main.js in
// spite of "noEmitOnError".
interface Item {
  readonly value: number;
}

export function change(item: Item): void {
  // @ts-ignore
  item.value = 1;
}
