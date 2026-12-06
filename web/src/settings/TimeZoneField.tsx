import { useMemo, useState } from 'react';
import { Button, ErrorLine, inputCls } from '../ui';

// A time zone box: an IANA name typed or picked from the browser's list,
// saved on its own. The server has the last word on what is a zone.
export function TimeZoneField({
  id,
  value,
  placeholder,
  allowEmpty,
  saving,
  error,
  onSave,
}: {
  id: string;
  value: string;
  placeholder?: string;
  allowEmpty?: boolean;
  saving: boolean;
  error: unknown;
  onSave: (zone: string) => void;
}) {
  const [text, setText] = useState(value);
  const [base, setBase] = useState(value);
  // The saved value changed underneath (saved here, or elsewhere): show it.
  if (base !== value) {
    setBase(value);
    setText(value);
  }
  const zones = useMemo(() => Intl.supportedValuesOf('timeZone'), []);
  const here = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const changed = text.trim() !== value;
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        onSave(text.trim());
      }}
    >
      <div className="flex gap-2">
        <input
          id={id}
          list={`${id}-zones`}
          value={text}
          placeholder={placeholder}
          onChange={(e) => setText(e.target.value)}
          autoComplete="off"
          spellCheck={false}
          className={`${inputCls} min-w-0 flex-1`}
        />
        <datalist id={`${id}-zones`}>
          {zones.map((z) => (
            <option key={z} value={z} />
          ))}
        </datalist>
        <Button
          type="submit"
          tone="primary"
          className="h-auto"
          disabled={saving || !changed || (!allowEmpty && !text.trim())}
        >
          Save
        </Button>
      </div>
      {here && here !== text.trim() && (
        <button
          type="button"
          onClick={() => setText(here)}
          className="mt-2 text-sm font-medium text-primary"
        >
          Use this device's zone ({here})
        </button>
      )}
      <ErrorLine error={error ?? undefined} />
    </form>
  );
}
