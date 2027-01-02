import { useFrame, useThree } from "@react-three/fiber";
import { useEffect, useMemo, useRef } from "react";
import { CanvasTexture, type OrthographicCamera, type Sprite } from "three";
import type { GroundPoint, Teammate } from "../../state/presenceStore";
import { groundPoint, placeTeammates, teammateLabel } from "../teammateAvatars";
import type { AvatarPlacement } from "../teammateAvatars";
import type { CitySceneModel } from "./sceneModel";

/** The size of a badge on screen, in pixels, whatever the camera's zoom. */
const BADGE = { width: 160, height: 36 };

/** Teammates exploring the city, and the buildings they are looking at. */
export function Teammates({
  model,
  teammates,
}: {
  model: CitySceneModel;
  teammates: readonly Teammate[];
}) {
  const placed = useMemo(() => placeTeammates(model, teammates), [model, teammates]);
  return (
    <group>
      {placed.map((avatar) => (
        <Avatar key={avatar.sessionId} {...avatar} />
      ))}
    </group>
  );
}

function drawBadge(
  canvas: HTMLCanvasElement,
  name: string,
  color: string,
  face?: HTMLImageElement,
) {
  const context = canvas.getContext("2d");
  if (!context) return;
  const radius = canvas.height / 2;
  context.clearRect(0, 0, canvas.width, canvas.height);
  context.font = "600 32px sans-serif";
  const width = Math.min(canvas.width, radius * 2 + context.measureText(name).width + 24);
  context.fillStyle = color;
  context.beginPath();
  context.roundRect(0, 0, width, canvas.height, radius);
  context.fill();
  context.fillStyle = "#ffffff";
  context.textBaseline = "middle";
  context.textAlign = "left";
  context.fillText(name, radius * 2 + 8, radius + 2);
  context.save();
  context.beginPath();
  context.arc(radius, radius, radius - 4, 0, Math.PI * 2);
  context.clip();
  if (face) context.drawImage(face, 4, 4, canvas.height - 8, canvas.height - 8);
  else {
    context.fillRect(0, 0, canvas.height, canvas.height);
    context.fillStyle = color;
    context.textAlign = "center";
    context.fillText(name.charAt(0).toUpperCase(), radius, radius + 2);
  }
  context.restore();
}

/** A name badge, with the GitHub picture once it has loaded. */
function useBadge(username: string, color: string, avatarUrl: string): CanvasTexture | null {
  const badge = useMemo(() => {
    if (typeof CanvasRenderingContext2D === "undefined") return null;
    const canvas = document.createElement("canvas");
    canvas.width = BADGE.width * 2;
    canvas.height = BADGE.height * 2;
    drawBadge(canvas, teammateLabel(username), color);
    return { canvas, texture: new CanvasTexture(canvas) };
  }, [username, color]);

  useEffect(() => {
    if (!badge || !avatarUrl) return;
    const face = new Image();
    face.crossOrigin = "anonymous"; // or the canvas could not become a texture
    face.referrerPolicy = "no-referrer";
    face.onload = () => {
      drawBadge(badge.canvas, teammateLabel(username), color, face);
      badge.texture.needsUpdate = true;
    };
    face.src = avatarUrl;
    return () => {
      face.onload = null;
    };
  }, [badge, avatarUrl, username, color]);

  useEffect(() => () => badge?.texture.dispose(), [badge]);
  return badge?.texture ?? null;
}

function Avatar({ username, avatarUrl, color, x, y, z, focus }: AvatarPlacement) {
  const texture = useBadge(username, color, avatarUrl);
  const sprite = useRef<Sprite>(null);
  useFrame(({ camera }) => {
    const zoom = (camera as OrthographicCamera).zoom || 1;
    sprite.current?.scale.set(BADGE.width / zoom, BADGE.height / zoom, 1);
  });
  return (
    <group>
      {texture ? (
        // The badge hangs from its picture, which marks the spot.
        <sprite
          ref={sprite}
          position={[x, y, z]}
          center={[BADGE.height / 2 / BADGE.width, 0.5]}
          renderOrder={11}
        >
          <spriteMaterial map={texture} depthTest={false} toneMapped={false} fog={false} />
        </sprite>
      ) : null}
      {focus ? (
        <mesh
          position={[focus.x, focus.y + 0.2, focus.z]}
          rotation={[-Math.PI / 2, 0, Math.PI / 4]}
          renderOrder={10}
        >
          <ringGeometry args={[focus.size * 0.75, focus.size, 4]} />
          <meshBasicMaterial color={color} depthTest={false} toneMapped={false} fog={false} />
        </mesh>
      ) : null}
    </group>
  );
}

/** Says where on the ground the user is pointing. */
export function PointerReporter({ onMove }: { onMove: (to: { pos: GroundPoint }) => void }) {
  const camera = useThree((s) => s.camera);
  const gl = useThree((s) => s.gl);
  useEffect(() => {
    const element = gl.domElement;
    const report = (event: PointerEvent) => {
      const pos = groundPoint(event, element.getBoundingClientRect(), camera);
      if (pos) onMove({ pos });
    };
    element.addEventListener("pointermove", report);
    return () => {
      element.removeEventListener("pointermove", report);
    };
  }, [camera, gl, onMove]);
  return null;
}
