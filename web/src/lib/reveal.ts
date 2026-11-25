// revealCut returns how many characters of `text` to show when the reveal has reached
// `pos`: it backs up to the last space so words appear whole, never half-typed.
export function revealCut(text: string, pos: number): number {
  const i = Math.floor(pos);
  if (i >= text.length) return text.length;
  const space = text.lastIndexOf(" ", i);
  return space > 0 ? space : i;
}
