import { fireEvent, render } from "@testing-library/react";
import { OrthographicCamera } from "three";
import { describe, expect, it, vi } from "vitest";

const element = document.createElement("div");
element.getBoundingClientRect = () => ({ left: 0, top: 0, width: 100, height: 100 }) as DOMRect;
const camera = new OrthographicCamera(-5, 5, 5, -5, 0.1, 100);
camera.position.set(0, 20, 0);
camera.lookAt(0, 0, 0);
camera.updateMatrixWorld();

vi.mock("@react-three/fiber", () => ({
  useFrame: () => undefined,
  useThree: (select: (state: unknown) => unknown) =>
    select({ camera, gl: { domElement: element } }),
}));

import { PointerReporter } from "./Teammates";

describe("PointerReporter", () => {
  it("says where on the ground the pointer is, until it is removed", () => {
    const onMove = vi.fn();
    const view = render(<PointerReporter onMove={onMove} />);
    const move = () => {
      fireEvent(element, new MouseEvent("pointermove", { clientX: 100, clientY: 50 }));
    };
    move();
    expect(onMove).toHaveBeenCalledOnce();
    expect(onMove).toHaveBeenCalledWith({ pos: { x: 5, z: expect.closeTo(0) as number } });
    view.unmount();
    move();
    expect(onMove).toHaveBeenCalledOnce();
  });
});
