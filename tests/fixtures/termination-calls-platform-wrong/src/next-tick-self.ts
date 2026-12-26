// The queue of process.nextTick is emptied before a timer gets its turn, so nothing else ever runs.
export function again(): void {
  process.nextTick((): void => {
    again();
  });
}
