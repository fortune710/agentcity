import type { Refusal } from "../lib/remoteCity";
import { signInHref } from "../lib/remoteCity";

const MESSAGES: Record<Refusal, { title: string; detail: string }> = {
  401: { title: "This city is private", detail: "Sign in to see it, if you were invited." },
  403: {
    title: "You do not have access to this city",
    detail: "Ask its owner to invite you.",
  },
  404: { title: "There is no city at this address", detail: "Check the link you were given." },
};

/** Says why a city is not shown, without saying anything about the city. */
export function AccessDenied({ code, cityId }: { code: Refusal; cityId: string }) {
  const { title, detail } = MESSAGES[code];
  return (
    <main className="app city-page">
      <h1>{title}</h1>
      <p>{detail}</p>
      {code === 401 ? (
        <a className="sign-in" href={signInHref(cityId)}>
          Sign in with GitHub
        </a>
      ) : null}
    </main>
  );
}
