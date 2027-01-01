// Each key has the type number and can be the text "length": then the write empties the list.
export function behindAssertion(): void {
  const key: number = "length" as unknown as number;
  const filled: number[] = [];
  while (filled.length < 3) {
    filled.push(1);
    filled[key] = 0;
  }
}

export function fromList(): void {
  const keys: number[] = ["length"] as unknown as number[];
  const filled: number[] = [];
  while (filled.length < 3) {
    filled.push(1);
    filled[keys[0]!] = 0;
  }
}

export function fromMethod(): void {
  const keys: number[] = ["length"] as unknown as number[];
  const filled: number[] = [];
  while (filled.length < 3) {
    filled.push(1);
    filled[keys.reduce((first: number, _second: number): number => first)] = 0;
  }
}

export function fromField(box: { key: number }): void {
  (box as { key: unknown }).key = "length";
  const filled: number[] = [];
  while (filled.length < 3) {
    filled.push(1);
    filled[box.key] = 0;
  }
}

export function fromParameter(key: number): void {
  key = "length" as unknown as number;
  const filled: number[] = [];
  while (filled.length < 3) {
    filled.push(1);
    filled[key] = 0;
  }
}
