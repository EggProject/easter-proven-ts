interface Later {
  then: (done: (value: number) => void) => void;
}
function row(): Later {
  return {
    then: (done: (value: number) => void): void => {
      void done;
      void Promise.resolve(row());
    },
  };
}
export async function f(): Promise<void> {
  await Promise.resolve(row());
}
