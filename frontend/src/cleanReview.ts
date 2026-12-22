import type { CleanItem } from "./api";

export const selectable = (item: CleanItem, pro: boolean) =>
  !item.Running && (!item.Pro || pro);

export const recommended = (item: CleanItem, pro: boolean) =>
  selectable(item, pro) &&
  item.Risk === "safe" &&
  item.Action === "trash" &&
  !item.Privileged &&
  item.Category !== "launch" &&
  item.Confidence !== "low";

export const permanent = (item: CleanItem) =>
  item.Action !== "trash" && item.Action !== "maintenance";

export function summarize(items: CleanItem[], pro: boolean) {
  let safe = 0,
    review = 0,
    locked = 0;
  let trash = 0,
    trashBytes = 0,
    remove = 0,
    removeBytes = 0,
    maintenance = 0;
  let privileged = false,
    unknown = false;
  for (const item of items) {
    privileged ||= item.Privileged;
    if (item.Action === "maintenance") {
      maintenance++;
      continue;
    }
    const size = Math.max(0, item.Size);
    if (!selectable(item, pro)) locked += size;
    else if (recommended(item, pro)) safe += size;
    else review += size;
    if (item.Action === "trash") {
      trash++;
      trashBytes += size;
    } else {
      remove++;
      removeBytes += size;
      unknown ||= item.Size < 0;
    }
  }
  return {
    safe,
    review,
    locked,
    total: safe + review + locked,
    trash,
    trashBytes,
    remove,
    removeBytes,
    maintenance,
    privileged,
    unknown,
  };
}
