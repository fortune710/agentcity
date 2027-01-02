// @vitest-environment node
import { RuleTester } from "eslint";
import tseslint from "typescript-eslint";
import { describe, it } from "vitest";
import rule from "./no-api-in-effect.js";

RuleTester.describe = describe;
RuleTester.it = it;

const tester = new RuleTester({ languageOptions: { parser: tseslint.parser } });

const inEffect = [{ messageId: "inEffect" }];
const invalid = (code) => ({ code, errors: inEffect });

tester.run("no-api-in-effect", rule, {
  valid: [
    // Effects that are not requests.
    `useEffect(() => { store.connect(); return () => store.close(); }, [store]);`,
    `useEffect(() => { void detectRendererBackend().then(setRenderer); }, []);`,
    `useEffect(() => { const t = setTimeout(() => setRolled(next()), delay); return () => clearTimeout(t); });`,
    `import { logger } from "../lib/logger"; useEffect(() => { logger.info("rendered"); }, []);`,
    `import type { Outline } from "../lib/api/syncServer"; useEffect(() => { const o: Outline = x; }, []);`,
    `useEffect(() => { void navigator.permissions.query(gpu); }, []);`,
    // Requests that an event makes.
    `import { patchVisibility } from "../lib/api/syncServer"; const share = () => patchVisibility(id, v);`,
    `const { mutate } = useMutation(options); const onClick = () => mutate();`,
    `const load = () => fetch("/api/cities"); const onClick = () => load(); useEffect(() => { focus(); }, []);`,
    // A local fetch of the same name is not the browser's.
    `const fetch = (x) => cache.get(x); useEffect(() => { fetch(1); }, []);`,
  ],
  invalid: [
    invalid(`useEffect(() => { void fetch("/api/cities"); }, []);`),
    invalid(`useLayoutEffect(() => { void window.fetch("/api/cities"); }, []);`),
    invalid(`React.useEffect(() => { void globalThis.fetch("/x"); }, []);`),
    invalid(`useInsertionEffect(() => { navigator.sendBeacon("/x", body); }, []);`),
    invalid(`useEffect(() => { const x = new XMLHttpRequest(); }, []);`),
    invalid(`useEffect(() => { const s = new EventSource("/x"); }, []);`),
    // The request functions themselves, called or handed on.
    invalid(
      `import { getCity } from "../lib/api/syncServer"; useEffect(() => { void getCity(id).then(set); }, [id]);`,
    ),
    invalid(
      `import * as api from "../lib/api/syncServer"; useEffect(() => { void api.getMe(); }, []);`,
    ),
    invalid(
      `import { getMe as who } from "./api/syncServer"; useEffect(() => { void ready.then(who); }, []);`,
    ),
    // Through a helper in the same file.
    invalid(
      `const load = async () => { await fetch("/x"); }; useEffect(() => { void load(); }, []);`,
    ),
    invalid(
      `function outer() { inner(); } function inner() { fetch("/x"); } useEffect(outer, []);`,
    ),
    invalid(
      `const load = useCallback(() => fetch("/x"), []); useEffect(() => { void load(); }, [load]);`,
    ),
    invalid(
      `const load = () => fetch("/x"); useEffect(() => { const t = setInterval(load, 1000); });`,
    ),
    // Through TanStack Query.
    invalid(`const share = useMutation(options); useEffect(() => { share.mutate(); }, []);`),
    invalid(
      `const { mutateAsync: send } = useMutation(options); useEffect(() => { void send(); }, []);`,
    ),
    invalid(`const { refetch } = useQuery(options); useEffect(() => { void refetch(); }, [id]);`),
    invalid(
      `const city = useQuery(options); useEffect(() => { const t = setInterval(city.refetch, 5000); });`,
    ),
    invalid(`useEffect(() => { void client.query(options); }, [client]);`),
    invalid(`useEffect(() => { void queryClient.prefetchQuery(options); }, []);`),
    invalid(`useEffect(() => { void client.invalidateQueries(); }, [tab]);`),
    // One report for each request in the effect.
    {
      code: `useEffect(() => { void fetch("/a"); void fetch("/b"); }, []);`,
      errors: [...inEffect, ...inEffect],
    },
  ],
});

// A recursive helper must not hang the rule.
tester.run("no-api-in-effect (recursion)", rule, {
  valid: [`function tick() { requestAnimationFrame(tick); } useEffect(() => { tick(); }, []);`],
  invalid: [],
});
