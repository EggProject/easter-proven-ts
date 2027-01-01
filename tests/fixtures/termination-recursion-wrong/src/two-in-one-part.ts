// CP100, three times: the two functions run each other, and each has a recursion of its own without an end.
export function first(value: number): number { return value > 5 ? second(value) : first(value + 0); }
export function second(value: number): number { return value > 7 ? first(value) : second(value + 0); }
