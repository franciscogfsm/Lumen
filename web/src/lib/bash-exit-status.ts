const UNTRUSTED_PREAMBLE = /^Untrusted tool output follows\.[^\r\n]*\r?\n/;

// unwrapUntrusted strips the untrusted-output boundary (open line, preamble, matching
// END line). Text without a complete frame comes back unchanged with untrusted=false.
export function unwrapUntrusted(output: string): { body: string; untrusted: boolean } {
  const trimmed = output.trimEnd();
  const frame = /^<<<UNTRUSTED_OUTPUT ([^\r\n]+)>>>>\r?\n/.exec(trimmed);
  if (!frame) return { body: output, untrusted: false };
  const end = `<<<END_UNTRUSTED_OUTPUT ${frame[1]}>>>>`;
  if (!trimmed.endsWith(`\n${end}`)) return { body: output, untrusted: false };
  const inner = trimmed.slice(frame[0].length, -(end.length + 1));
  return { body: inner.replace(UNTRUSTED_PREAMBLE, "").trimEnd(), untrusted: true };
}

// prettyJson re-indents text that is a whole JSON object or array; anything else is returned as is.
export function prettyJson(text: string): string {
  const s = text.trim();
  if (!/^[[{]/.test(s)) return text;
  try {
    return JSON.stringify(JSON.parse(s), null, 2);
  } catch {
    return text;
  }
}

// Norma appends this status after the collected process output. The optional
// untrusted-output boundary encloses the status as well as the process output.
export function reportsBashExit127(output: string): boolean {
  const { body, untrusted } = unwrapUntrusted(output);
  if (!untrusted && /^<<<UNTRUSTED_OUTPUT /.test(output)) return false;
  return /\r?\n\r?\n\[exit code 127\]$/.test(body.trimEnd());
}
