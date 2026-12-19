import type { ReactNode } from "react";

/** Bloc de réglages toujours ouvert, à la place d’un accordéon (titre = h2). */
export function SourcePanel({
  title,
  description,
  children,
}: {
  title: ReactNode;
  description?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="rounded-xl border border-border bg-surface">
      <header className="border-b border-border px-5 py-4">
        <h2 className="text-sm font-semibold text-fg">{title}</h2>
        {description ? <p className="mt-1 text-sm text-fg-muted">{description}</p> : null}
      </header>
      {children}
    </section>
  );
}
