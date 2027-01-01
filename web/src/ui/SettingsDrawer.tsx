import { useState } from "react";
import {
  parseSettings,
  REDUCED_EFFECTS,
  WEATHER_SETTINGS,
  type VisualSettings,
} from "../state/visualSettings";
import { TIMES_OF_DAY } from "../state/weather";

const FIELDS = [
  { key: "weather", label: "Weather", options: WEATHER_SETTINGS },
  { key: "timeOfDay", label: "Time of day", options: TIMES_OF_DAY },
  { key: "reducedEffects", label: "Reduced effects", options: REDUCED_EFFECTS },
] as const;

export interface SettingsDrawerProps {
  settings: VisualSettings;
  onChange: (change: Partial<VisualSettings>) => void;
}

export function SettingsDrawer({ settings, onChange }: SettingsDrawerProps) {
  const [open, setOpen] = useState(false);
  return (
    <div
      className="settings"
      onKeyDown={(event) => {
        if (event.key === "Escape") setOpen(false);
      }}
    >
      <button
        type="button"
        aria-expanded={open}
        onClick={() => {
          setOpen((current) => !current);
        }}
      >
        Settings
      </button>
      {open ? (
        <div className="settings-panel" role="group" aria-label="visual settings">
          {FIELDS.map(({ key, label, options }) => (
            <label key={key}>
              {label}
              <select
                value={settings[key]}
                onChange={(event) => {
                  onChange(parseSettings({ [key]: event.target.value }));
                }}
              >
                {options.map((option) => (
                  <option key={option} value={option}>
                    {option}
                  </option>
                ))}
              </select>
            </label>
          ))}
          <small>Saved in this browser only.</small>
        </div>
      ) : null}
    </div>
  );
}
