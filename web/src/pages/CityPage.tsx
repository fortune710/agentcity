import { useEffect, useState } from "react";
import { logger } from "../lib/logger";
import { signInHref, type RemoteCity, type Visibility } from "../lib/remoteCity";
import { CityCanvas } from "../scene/CityCanvas";
import type { RendererBackend } from "../scene/renderer/types";
import type { Teammate } from "../state/presenceStore";
import { useDetectedRenderer } from "../scene/renderer/useDetectedRenderer";
import { detectBrowser } from "../state/clientLogger";
import { useVisualSettings } from "../state/visualSettings";
import { RendererBadge } from "../ui/RendererBadge";
import { VerificationBadge } from "../ui/VerificationBadge";
import { AccessDenied } from "./AccessDenied";
import { useCityPage } from "./useCityPage";
import { usePresence } from "./usePresence";

function ShareControl({
  visibility,
  onShare,
}: {
  visibility: Visibility;
  onShare: (next: Visibility) => void;
}) {
  const [asking, setAsking] = useState(false);
  if (visibility === "public") {
    return (
      <button
        type="button"
        onClick={() => {
          onShare("private");
        }}
      >
        Make private
      </button>
    );
  }
  if (!asking) {
    return (
      <button
        type="button"
        onClick={() => {
          setAsking(true);
        }}
      >
        Make public
      </button>
    );
  }
  return (
    <span className="share-warning">
      Anyone with the link will see your file paths and sizes.
      <button
        type="button"
        onClick={() => {
          setAsking(false);
          onShare("public");
        }}
      >
        Yes, make public
      </button>
      <button
        type="button"
        onClick={() => {
          setAsking(false);
        }}
      >
        Cancel
      </button>
    </span>
  );
}

function Inspector({
  city,
  buildingId,
  onClose,
}: {
  city: RemoteCity;
  buildingId: string;
  onClose: () => void;
}) {
  const building = city.snapshot.buildings.find((candidate) => candidate.id === buildingId);
  if (!building) return null;
  return (
    <aside className="inspector" aria-label="building">
      <strong>{building.path ?? "empty lot"}</strong>
      <dl>
        <dt>Language</dt>
        <dd>{building.language}</dd>
        <dt>Lines</dt>
        <dd>{building.loc}</dd>
        <dt>Bytes</dt>
        <dd>{city.bytes[buildingId]}</dd>
        <dt>Kind</dt>
        <dd>{building.tier}</dd>
      </dl>
      <button type="button" onClick={onClose}>
        Close
      </button>
    </aside>
  );
}

function AlsoHere({ teammates }: { teammates: readonly Teammate[] }) {
  if (teammates.length === 0) return null;
  return (
    <ul className="teammates" aria-label="also here">
      {teammates.map((teammate) => (
        <li key={teammate.sessionId}>
          {teammate.avatarUrl ? (
            <img src={teammate.avatarUrl} alt="" referrerPolicy="no-referrer" />
          ) : null}
          {teammate.username}
        </li>
      ))}
    </ul>
  );
}

function useRenderedLog(cityId: string, renderer: RendererBackend | null, city: RemoteCity) {
  const { verification } = city;
  useEffect(() => {
    if (!renderer) return;
    logger.info("city_page.rendered", {
      city_id: cityId,
      renderer,
      browser: detectBrowser(navigator.userAgent),
      verification,
    });
  }, [cityId, renderer, verification]);
}

function CityView({
  cityId,
  city,
  self,
  onAccessEnded,
  children,
}: {
  cityId: string;
  city: RemoteCity;
  /** The signed-in member looking, who takes part in presence. */
  self: string | null;
  onAccessEnded: () => void;
  children: React.ReactNode;
}) {
  const renderer = useDetectedRenderer();
  const visual = useVisualSettings(window.location.search);
  const [picked, setPicked] = useState<string | null>(null);
  const { teammates, move } = usePresence(cityId, self, onAccessEnded);
  const pick = (buildingId: string | null) => {
    setPicked(buildingId);
    move?.({ focusedBuildingId: buildingId });
  };
  useRenderedLog(cityId, renderer, city);
  return (
    <main className="app app-scene">
      <header className="city-header">
        <h1>{city.name}</h1>
        <VerificationBadge verification={city.verification} />
        <span className="badge">{city.visibility === "public" ? "Public" : "Private"}</span>
        <span>{city.snapshot.buildings.length} buildings</span>
        {renderer ? <RendererBadge renderer={renderer} /> : null}
        <AlsoHere teammates={teammates} />
        {children}
      </header>
      <div className="viewport" aria-label="city viewport" data-renderer={renderer ?? "pending"}>
        {renderer ? (
          <CityCanvas
            renderer={renderer}
            snapshot={city.snapshot}
            onPick={pick}
            settings={visual.settings}
            settingsReady={visual.ready}
            presence={self ? { teammates, onMove: move } : undefined}
          />
        ) : null}
        {picked ? (
          <Inspector
            city={city}
            buildingId={picked}
            onClose={() => {
              pick(null);
            }}
          />
        ) : null}
      </div>
    </main>
  );
}

/** The page of a synced city, at /c/{cityId}. It changes nothing but who may see it. */
export function CityPage({ cityId }: { cityId: string }) {
  const { load, user, reload, share, shareFailed, leave } = useCityPage(cityId);

  if (load.status === "denied") return <AccessDenied code={load.code} cityId={cityId} />;
  if (load.status !== "ok") {
    return (
      <main className="app city-page">
        {load.status === "loading" ? (
          <p role="status">Loading city…</p>
        ) : (
          <>
            <p role="alert">The city could not be loaded.</p>
            <button type="button" onClick={reload}>
              Try again
            </button>
          </>
        )}
      </main>
    );
  }

  return (
    <CityView
      cityId={cityId}
      city={load.city}
      self={load.city.role ? user : null}
      onAccessEnded={reload}
    >
      {load.city.role === "owner" ? (
        <ShareControl
          visibility={load.city.visibility}
          onShare={(next) => {
            share(next);
          }}
        />
      ) : null}
      {shareFailed ? <span role="alert">Who can see the city could not be changed.</span> : null}
      <span className="account">
        {user ? (
          <>
            <span>{user}</span>
            <button
              type="button"
              onClick={() => {
                leave();
              }}
            >
              Sign out
            </button>
          </>
        ) : (
          <a href={signInHref(cityId)}>Sign in</a>
        )}
      </span>
    </CityView>
  );
}
