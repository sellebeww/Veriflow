// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Vassel Goleyu

import {
  useEffect,
  useId,
  useRef,
  useState,
  type ComponentProps,
  type ReactNode,
} from "react";
import { messages as m } from "../i18n";

type Variant = "primary" | "secondary" | "ghost" | "danger";
export function Button({
  variant = "primary",
  className = "",
  ...props
}: ComponentProps<"button"> & { variant?: Variant }) {
  return (
    <button
      type="button"
      {...props}
      className={`button button-${variant} ${className}`}
    />
  );
}
type FieldProps = { label: string; error?: string; hint?: string };
export function Field({
  label,
  error,
  hint,
  children,
}: FieldProps & {
  children: (props: {
    id: string;
    "aria-invalid": boolean;
    "aria-describedby"?: string;
  }) => ReactNode;
}) {
  const id = useId();
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      {children({
        id,
        "aria-invalid": !!error,
        "aria-describedby": error || hint ? `${id}-detail` : undefined,
      })}
      {(error || hint) && (
        <small id={`${id}-detail`} className={error ? "field-error" : "muted"}>
          {error || hint}
        </small>
      )}
    </div>
  );
}
export function Input({
  label,
  error,
  hint,
  ...props
}: FieldProps & ComponentProps<"input">) {
  return (
    <Field label={label} error={error} hint={hint}>
      {(aria) => <input {...props} {...aria} />}
    </Field>
  );
}
export function Select({
  label,
  error,
  hint,
  children,
  ...props
}: FieldProps & ComponentProps<"select">) {
  return (
    <Field label={label} error={error} hint={hint}>
      {(aria) => (
        <select {...props} {...aria}>
          {children}
        </select>
      )}
    </Field>
  );
}
export function Textarea({
  label,
  error,
  hint,
  ...props
}: FieldProps & ComponentProps<"textarea">) {
  return (
    <Field label={label} error={error} hint={hint}>
      {(aria) => <textarea {...props} {...aria} />}
    </Field>
  );
}
type Tone = "good" | "wait" | "bad" | "neutral";
export function Icon({ tone }: { tone: Tone }) {
  return (
    <svg
      className="icon"
      viewBox="0 0 24 24"
      aria-hidden="true"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
    >
      <circle cx="12" cy="12" r="9" />
      <path
        d={
          tone === "good"
            ? "m8 12 3 3 5-6"
            : tone === "bad"
              ? "m9 9 6 6m0-6-6 6"
              : tone === "wait"
                ? "M12 7v5l3 2"
                : "M8 12h8"
        }
      />
    </svg>
  );
}
export function Badge({
  children,
  tone = "neutral",
}: {
  children: ReactNode;
  tone?: Tone;
}) {
  return (
    <span className={`badge tone-${tone}`}>
      <Icon tone={tone} />
      {children}
    </span>
  );
}
export function Card({
  children,
  className = "",
  ...props
}: ComponentProps<"section">) {
  return (
    <section {...props} className={`card ${className}`}>
      {children}
    </section>
  );
}
export function Flash({
  children,
  tone = "good",
}: {
  children: ReactNode;
  tone?: Tone;
}) {
  return (
    <div
      className={`flash tone-${tone}`}
      role={tone === "bad" ? "alert" : "status"}
    >
      <Icon tone={tone} />
      <span>{children}</span>
    </div>
  );
}
export function Banner({
  children,
  simulation = false,
}: {
  children: ReactNode;
  simulation?: boolean;
}) {
  return (
    <aside className={`banner ${simulation ? "simulation-banner" : ""}`}>
      <Badge tone={simulation ? "wait" : "neutral"}>
        {simulation ? m.simulation : children}
      </Badge>
      {simulation && <span>{children}</span>}
    </aside>
  );
}
export function Steps({
  items,
  current,
}: {
  items: readonly string[];
  current: number;
}) {
  return (
    <ol className="steps">
      {items.map((label, index) => (
        <li key={label} aria-current={index === current ? "step" : undefined}>
          <Icon
            tone={
              index < current ? "good" : index === current ? "wait" : "neutral"
            }
          />
          <span>
            {label}
            <small>
              {index < current
                ? m.complete
                : index === current
                  ? m.active
                  : m.pending}
            </small>
          </span>
        </li>
      ))}
    </ol>
  );
}
export function Table({
  headers,
  children,
  label,
}: {
  headers: readonly string[];
  children: ReactNode;
  label: string;
}) {
  return (
    <div className="table-scroll" role="region" aria-label={label} tabIndex={0}>
      <table aria-label={label}>
        <thead>
          <tr>
            {headers.map((h) => (
              <th key={h} scope="col">
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
    </div>
  );
}
export function Copy({
  value,
  label = m.copy,
  onFail,
}: {
  value: string;
  label?: string;
  onFail?: () => void;
}) {
  const [result, setResult] = useState("");
  useEffect(() => {
    if (!result) {
      return;
    }
    const timer = setTimeout(() => setResult(""), 3000);
    return () => clearTimeout(timer);
  }, [result, value]);
  return (
    <>
      <Button
        variant="secondary"
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(value);
            setResult(m.copied);
          } catch {
            setResult(m.copyFailed);
            onFail?.();
          }
        }}
      >
        {label}
      </Button>
      {result && (
        <span role="status" className="muted">
          {result}
        </span>
      )}
    </>
  );
}
export function Hash({ value }: { value: string }) {
  const [expanded, setExpanded] = useState(false);
  const id = useId();
  return (
    <div className="hash">
      <code id={id}>
        {expanded || value.length < 26 ? value : m.truncated(value)}
      </code>
      <div className="actions">
        <Copy value={value} onFail={() => setExpanded(true)} />
        {value.length >= 26 && (
          <Button
            variant="ghost"
            aria-expanded={expanded}
            aria-controls={id}
            onClick={() => setExpanded(!expanded)}
          >
            {expanded ? m.collapse : m.expand}
          </Button>
        )}
      </div>
    </div>
  );
}
export function Confirm({
  title,
  children,
  confirm,
  busy,
  close,
  run,
}: {
  title: string;
  children: ReactNode;
  confirm: string;
  busy: boolean;
  close: () => void;
  run: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const id = useId(),
    details = useId();
  useEffect(() => {
    const dialog = ref.current;
    const previous = document.activeElement;
    dialog?.showModal();
    cancelRef.current?.focus();
    return () => {
      if (dialog?.open) {
        dialog.close();
      }
      if (previous instanceof HTMLElement) {
        previous.focus();
      }
    };
  }, []);
  return (
    <dialog
      ref={ref}
      aria-labelledby={id}
      aria-describedby={details}
      onCancel={(e) => {
        e.preventDefault();
        if (!busy) {
          close();
        }
      }}
    >
      <div className="stack">
        <h2 id={id}>{title}</h2>
        <div id={details} className="stack">
          {children}
        </div>
        <div className="actions">
          <Button
            ref={cancelRef}
            variant="secondary"
            disabled={busy}
            onClick={close}
          >
            {m.cancel}
          </Button>
          <Button variant="danger" disabled={busy} onClick={run}>
            {confirm}
          </Button>
        </div>
      </div>
    </dialog>
  );
}
