// The checks of the parameters read the names of a pattern, so the pattern runs in front of them.
export class Kept {
  count = 0;
  public set items([first, ...others]: readonly number[]) { this.count = others.length; }
}
export function further([first, ...others]: readonly number[], ...more: readonly number[]): number { return others.length + more.length; }
export const arrow = ([first, ...others]: readonly number[], ...more: readonly number[]): number => others.length + more.length;
