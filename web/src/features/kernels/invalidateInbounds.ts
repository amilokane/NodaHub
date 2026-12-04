import { client } from "../../api";
export function invalidateInbounds(id: number) {
  for (const key of [
    "inbounds",
    "relays",
    `nodes/${id}/inbounds`,
    "nodes",
    `nodes/${id}`,
    "dashboard",
  ])
    void client.invalidateQueries({ queryKey: [key] });
}
