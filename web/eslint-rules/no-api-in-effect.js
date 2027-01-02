/**
 * No requests to a server from an effect: read with useQuery, write with
 * useMutation from an event handler. It follows helpers declared in the same
 * file; it cannot follow a value handed in from another one.
 */

const EFFECTS = new Set(["useEffect", "useLayoutEffect", "useInsertionEffect"]);

/** A relative import of the folder that makes the requests. */
const API_MODULE = /^\.{1,2}(\/.*)?\/api(\/|$)/;

const BROWSER_REQUESTS = new Set(["XMLHttpRequest", "EventSource"]);
const GLOBAL_OBJECTS = new Set(["window", "globalThis", "self"]);
const HOOK_RESULTS = new Set(["mutate", "mutateAsync", "refetch"]);

/** TanStack Query methods that ask the server. `query` is handled apart: it is a common name. */
const QUERY_METHODS = new Set([
  ...HOOK_RESULTS,
  "fetchQuery",
  "fetchInfiniteQuery",
  "prefetchQuery",
  "prefetchInfiniteQuery",
  "ensureQueryData",
  "ensureInfiniteQueryData",
  "infiniteQuery",
  "refetchQueries",
  "invalidateQueries",
  "resetQueries",
]);

const isFunction = (node) =>
  node?.type === "FunctionDeclaration" ||
  node?.type === "FunctionExpression" ||
  node?.type === "ArrowFunctionExpression";

const calleeName = (node) => {
  if (node.type === "Identifier") return node.name;
  return node.type === "MemberExpression" ? node.property.name : undefined;
};

/** The first definition of a name where it is used, or undefined for a global. */
function definitionOf(source, identifier) {
  for (let scope = source.getScope(identifier); scope; scope = scope.upper) {
    const variable = scope.set.get(identifier.name);
    if (variable) return variable.defs[0];
  }
  return undefined;
}

const isApiImport = (definition) =>
  definition?.type === "ImportBinding" &&
  API_MODULE.test(definition.parent.source.value) &&
  definition.parent.importKind !== "type" &&
  definition.node.importKind !== "type";

/** `const { mutate: send } = useMutation(…)` makes send a request. */
const isHookResult = (definition) =>
  definition?.type === "Variable" &&
  definition.node.id.type === "ObjectPattern" &&
  definition.node.id.properties.some(
    (property) =>
      property.type === "Property" &&
      property.value === definition.name &&
      HOOK_RESULTS.has(property.key.name),
  );

/** The function a name stands for, when it is declared in this file. */
function functionOf(definition) {
  if (definition?.type === "FunctionName") return definition.node;
  if (definition?.type !== "Variable") return undefined;
  const value = definition.node.init;
  const wrapped = value?.type === "CallExpression" && calleeName(value.callee) === "useCallback";
  const inner = wrapped ? value.arguments[0] : value;
  return isFunction(inner) ? inner : undefined;
}

/** Whether calling this expression would make a request. */
function isRequest(source, node) {
  if (node.type === "Identifier") {
    const definition = definitionOf(source, node);
    if (!definition) return node.name === "fetch";
    return isApiImport(definition) || isHookResult(definition);
  }
  if (node.type !== "MemberExpression" || node.property.type !== "Identifier") return false;
  const method = node.property.name;
  const owner = node.object.type === "MemberExpression" ? node.object.property : node.object;
  const name = owner.type === "Identifier" ? owner.name : "";
  if (QUERY_METHODS.has(method)) return true;
  if (method === "query") return /client$/i.test(name);
  if (method === "fetch") return GLOBAL_OBJECTS.has(name);
  if (method === "sendBeacon") return name === "navigator";
  if (node.object.type !== "Identifier") return false;
  const definition = definitionOf(source, node.object);
  return definition?.type === "ImportBinding" && isApiImport(definition);
}

/** Every node under one, itself included. */
function* walk(source, node) {
  yield node;
  for (const key of source.visitorKeys[node.type] ?? []) {
    for (const child of [node[key]].flat()) {
      if (child?.type) yield* walk(source, child);
    }
  }
}

/** The calls in a function body that end in a request, following local helpers. */
function requestsIn(source, root, seen = new Set()) {
  seen.add(root);
  const found = [];
  for (const node of walk(source, root)) {
    if (node.type === "NewExpression") {
      if (BROWSER_REQUESTS.has(node.callee.name)) found.push(node);
      continue;
    }
    if (node.type !== "CallExpression") continue;
    // What is called, and what is handed over to be called later.
    const used = [node.callee, ...node.arguments];
    const viaHelper = used.some((expression) => {
      if (expression.type !== "Identifier") return false;
      const helper = functionOf(definitionOf(source, expression));
      return helper && !seen.has(helper) && requestsIn(source, helper, new Set(seen)).length > 0;
    });
    if (viaHelper || used.some((expression) => isRequest(source, expression))) found.push(node);
  }
  return found;
}

export default {
  meta: {
    type: "problem",
    docs: { description: "disallow requests to a server from an effect" },
    messages: {
      inEffect:
        "Don't call a server from an effect. Read with useQuery, or write with useMutation from an event handler (see src/queries).",
    },
    schema: [],
  },
  create(context) {
    const source = context.sourceCode;
    return {
      CallExpression(node) {
        if (!EFFECTS.has(calleeName(node.callee))) return;
        const effect = node.arguments[0];
        if (!effect) return;
        const body = isFunction(effect)
          ? effect
          : effect.type === "Identifier" && functionOf(definitionOf(source, effect));
        if (!body) return;
        for (const request of requestsIn(source, body)) {
          context.report({ node: request, messageId: "inEffect" });
        }
      },
    };
  },
};
