export function emptied(values: readonly number[]): number {
  const heap = [...values];
  while (heap.length > 0) {
    const last = heap.pop() ?? 0;
    if (heap.length > 0) {
      heap[0] = last;
    }
  }
  return heap.length;
}

export function emptiedWrong(values: readonly number[]): number {
  const heap = [...values];
  while (heap.length > 0) {
    const last = heap.pop() ?? 0;
    heap[0] = last;
  }
  return heap.length;
}
