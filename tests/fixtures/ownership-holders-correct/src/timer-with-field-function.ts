import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export class Search {
  private timer: ReturnType<typeof setTimeout> | undefined = undefined;
  text: string = "";
  private readonly finish = (): void => {
    this.text = "";
  };
  input(text: string): void {
    this.text = text;
    clearTimeout(this.timer);
    this.timer = setTimeout(this.finish, 200);
  }
}
