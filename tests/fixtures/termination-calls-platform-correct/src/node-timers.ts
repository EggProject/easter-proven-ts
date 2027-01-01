// The timers of Node.js call the function later, so a function that starts itself again lets others run.
export function repeat(): void {
  const timer = setTimeout((): void => {
    clearTimeout(timer);
    repeat();
  }, 10);
}
export function repeatSoon(): void {
  setImmediate((): void => {
    repeatSoon();
  });
}
export function repeatOften(): void {
  const timer = setInterval((): void => {
    clearInterval(timer);
    repeatOften();
  }, 10);
}
