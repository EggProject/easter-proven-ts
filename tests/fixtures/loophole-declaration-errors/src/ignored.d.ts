// @ts-ignore
export interface Cell<out Item> {
  readonly put: (item: Item) => void;
}
