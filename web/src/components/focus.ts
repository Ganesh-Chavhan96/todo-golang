/** For after a row with the focused button is removed. */
export function focusMainHeading(): void {
  document.querySelector('h1')?.focus();
}
