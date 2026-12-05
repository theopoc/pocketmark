import { Icon } from "../../components/icon";

// Visual treatment per capture status. Labels stay with the caller so the
// displayed wording has a single source; this map only owns icon and tooltip.
const captureStatusVisuals = {
  pending: {
    icon: "spinner",
    hint: "Saving starts when earlier captures finish",
  },
  processing: { icon: "spinner", hint: "Saving the page text and assets" },
  ready: { icon: "circle-check", hint: "Page text and assets are saved" },
  failed: {
    icon: "circle-alert",
    hint: "Capture failed. Open the bookmark to retry.",
  },
  saved: { icon: "circle-dashed", hint: "No saved copy of this page yet" },
};

export function captureStatusKind(status) {
  return Object.hasOwn(captureStatusVisuals, status) && status !== "saved"
    ? status
    : "saved";
}

export function CaptureStatus({ status, label }) {
  const kind = captureStatusKind(status);
  const { icon, hint } = captureStatusVisuals[kind];
  const busy = icon === "spinner";
  return (
    <span className={`card-state ${kind}`} title={hint} data-status={kind}>
      {busy ? (
        <>
          <Icon name="spinner" className="icon status-spinner" />
          <Icon name="clock" className="icon status-still" />
        </>
      ) : (
        <Icon name={icon} />
      )}
      {label}
    </span>
  );
}
