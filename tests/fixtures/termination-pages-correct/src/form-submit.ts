export function start(form: HTMLFormElement): void {
  form.addEventListener("submit", (event: SubmitEvent): void => {
    event.preventDefault();
    const data = new FormData(form);
    console.log(data.get("name"));
    form.reset();
  });
}
