import { useId } from "react";

export interface VerificationBadgeProps {
  /** City.verification as the server sends it. */
  verification: string | undefined;
}

export function VerificationBadge({ verification }: VerificationBadgeProps) {
  const tooltip = useId();
  // Only what is known is claimed.
  if (verification !== "self_reported") {
    return null;
  }
  return (
    <span
      className="badge verification-badge"
      data-testid="verification-badge"
      tabIndex={0}
      aria-describedby={tooltip}
    >
      Self-Reported
      <span className="verification-tooltip" role="tooltip" id={tooltip}>
        Line counts come from the owner&apos;s machine. They have not been checked against the
        repository.
      </span>
    </span>
  );
}
