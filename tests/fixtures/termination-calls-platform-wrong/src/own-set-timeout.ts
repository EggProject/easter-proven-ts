// A function of the project that has the name of a timer calls its callback at once.
const setTimeout = (run: () => void): void => {
  run();
};
export function again(): void {
  setTimeout((): void => {
    again();
  });
}
