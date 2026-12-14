// A step's params as the step editor sends them: the API sets one key per
// entry and removes one with an empty value, leaving keys not named alone.
export type Param = { key: string; value: string };

// paramEdits is what turns params b into d, as the API takes it: a value
// for each key set or changed, in the form's order, and an empty one for
// each key gone (a row emptied of its value is gone too). Rows without a
// key are left out.
export function paramEdits(b: Param[], d: Param[]): Param[] {
  const now = d
    .map((p) => ({ key: p.key.trim(), value: p.value.trim() }))
    .filter((p) => p.key);
  const out: Param[] = b
    .filter((p) => !now.some((x) => x.key === p.key && x.value))
    .map((p) => ({ key: p.key, value: '' }));
  for (const p of now) {
    const was = b.find((x) => x.key === p.key);
    if (p.value && was?.value !== p.value) out.push(p);
  }
  return out;
}
