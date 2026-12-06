import type { TFunction } from "i18next";
import {
  type LatencyPointResult,
  type LatencyTarget,
  type Node,
  client,
} from "../../api";

export function effectiveTargets(node: Node, targets: LatencyTarget[]) {
  const custom = node.latency_targets;
  return targets.filter((target) =>
    custom ? custom.points.includes(target.name) : target.enabled,
  );
}

export function currentLatencyPoints(node: Node, targets: LatencyTarget[]) {
  const endpoints = new Map(
    targets.map(({ name, host, port }) => [
      name,
      `${host.includes(":") ? `[${host}]` : host}:${port}`,
    ]),
  );
  return (node.latency?.points ?? []).filter(
    (point) => point.endpoint && endpoints.get(point.name) === point.endpoint,
  );
}

export function severity(point: LatencyPointResult) {
  if (!point.ok) return 3;
  if (point.latency_ms >= 300 || point.loss_pct >= 50) return 2;
  if (point.latency_ms >= 100 || point.loss_pct > 0) return 1;
  return 0;
}

export function worstPoint(points: LatencyPointResult[]) {
  return points.reduce<LatencyPointResult | undefined>((worst, point) => {
    if (!worst) return point;
    const order =
      severity(point) - severity(worst) || point.latency_ms - worst.latency_ms;
    return order > 0 ? point : worst;
  }, undefined);
}

export function resultText(
  t: TFunction,
  point: Pick<LatencyPointResult, "ok" | "latency_ms">,
) {
  return point.ok
    ? t("latencyUI.ms", { value: point.latency_ms })
    : t("latencyUI.unreachable");
}

export async function updateNodeCaches(
  node: Node,
  update: (current: Node) => Node,
  { insertIfMissing = false } = {},
) {
  const detail = [`nodes/${node.id}`];
  await Promise.all([
    client.cancelQueries({ queryKey: ["nodes"], exact: true }),
    client.cancelQueries({ queryKey: detail, exact: true }),
  ]);
  client.setQueryData<Node[]>(["nodes"], (list) => {
    if (insertIfMissing && !list?.some((item) => item.id === node.id)) {
      return [...(list ?? []), update(node)];
    }
    return list?.map((item) => (item.id === node.id ? update(item) : item));
  });
  client.setQueryData<Node>(detail, (current) => update(current ?? node));
}

export async function removeNodeCaches(id: number) {
  const path = `nodes/${id}`;
  await client.cancelQueries({ queryKey: ["nodes"], exact: true });
  client.setQueryData<Node[]>(["nodes"], (list) =>
    list?.filter((item) => item.id !== id),
  );
  client.removeQueries({
    predicate: ({ queryKey: [key, owner] }) =>
      key === path ||
      (typeof key === "string" && key.startsWith(`${path}/`)) ||
      (key === "latencyHistory" && owner === id),
  });
  void client.invalidateQueries({ queryKey: ["inbounds"] });
}
