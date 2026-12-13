/* eslint-disable react-refresh/only-export-components -- shared section helpers, not a component module */
import { cn } from "@/utils/cn";

export function sectionClass(dirty: boolean) {
  return cn(
    "density-pad scroll-mt-16 rounded-lg border bg-card p-6",
    dirty ? "border-amber-500/60" : "border-sidebar-border"
  );
}

export function UnsavedMark({ label }: { label: string }) {
  return (
    <span className="rounded-full border border-amber-500/40 bg-amber-500/10 px-2 py-0.5 text-xs font-medium text-amber-700 dark:text-amber-300">
      {label}
    </span>
  );
}

