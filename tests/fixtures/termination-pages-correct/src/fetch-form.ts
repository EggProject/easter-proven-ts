export function start(form: HTMLFormElement): void {
  form.addEventListener("submit", (event: SubmitEvent): void => {
    event.preventDefault();
    fetch(form.action, { method: "POST", body: new FormData(form) })
      .then((answer: Response): void => {
        form.hidden = answer.ok;
      })
      .catch((caught: unknown): void => {
        console.error(caught);
      });
  });
}
