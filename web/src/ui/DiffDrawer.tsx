export interface DiffHunk {
  header: string;
  lines: string[];
}

export interface DiffDrawerProps {
  open: boolean;
  buildingId: string;
  path: string;
  mode: "git" | "preview";
  hunks?: DiffHunk[];
  preview?: string;
  onClose: () => void;
}

export function DiffDrawer({
  open,
  buildingId,
  path,
  mode,
  hunks = [],
  preview,
  onClose,
}: DiffDrawerProps) {
  if (!open) return null;
  return (
    <aside className="diff-drawer" role="dialog" aria-label={`Diff for ${path}`}>
      <header>
        <strong>{path}</strong>
        <button type="button" onClick={onClose} aria-label="Close diff">
          Close
        </button>
      </header>
      <p className="meta">
        {buildingId} · {mode === "git" ? "unified diff" : "file preview"}
      </p>
      {mode === "git" ? (
        <pre>
          {hunks.map((h) => (
            <code key={h.header}>
              {h.header}
              {"\n"}
              {h.lines.join("\n")}
              {"\n"}
            </code>
          ))}
        </pre>
      ) : (
        <pre>{preview ?? "(empty)"}</pre>
      )}
    </aside>
  );
}
