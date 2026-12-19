import { useEffect, useId, useState } from "react";

/** Password-style field for subscription URLs and proxy links. Hidden until the user reveals it. */
export function SecretLinkField({
  label,
  value,
  onChange,
  required,
  placeholder,
  disabled,
  className,
  inputClassName,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  required?: boolean;
  placeholder?: string;
  disabled?: boolean;
  className?: string;
  inputClassName?: string;
}) {
  const [visible, setVisible] = useState(false);
  const inputId = useId();

  useEffect(() => {
    if (!value) setVisible(false);
  }, [value]);

  return (
    <label className={className ?? "font-label-md text-label-md text-on-surface-variant"} htmlFor={inputId}>
      {label}
      <span className="mt-1 flex items-center gap-2">
        <input
          id={inputId}
          className={
            inputClassName ??
            "w-full rounded-lg border border-outline-variant bg-background px-2.5 py-1.5 font-body-md text-body-md outline-none focus:border-secondary"
          }
          value={value}
          onChange={(e) => onChange(e.target.value)}
          required={required}
          disabled={disabled}
          type={visible ? "text" : "password"}
          autoComplete="off"
          spellCheck={false}
          autoCapitalize="off"
          autoCorrect="off"
          placeholder={placeholder}
        />
        <button
          type="button"
          className="shrink-0 rounded-lg border border-outline-variant px-2 py-1.5 font-label-md text-label-md hover:bg-surface-container disabled:opacity-40"
          disabled={disabled}
          aria-pressed={visible}
          aria-label={visible ? "隐藏链接" : "显示链接"}
          onClick={() => setVisible((v) => !v)}
        >
          {visible ? "隐藏" : "显示"}
        </button>
      </span>
    </label>
  );
}
