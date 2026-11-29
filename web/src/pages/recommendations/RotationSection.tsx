// In rotation: the rows a page can use but isn't showing right now, and the
// rows Ether makes for each viewer. A row is either on the page, in rotation
// or gone; there is no separate list of hidden rows. Turning one of Ether's
// row types off stores it hidden on the page, which is what keeps Ether from
// picking it.
import { Badge, Button, Checkbox, Switch, cn } from "@braedonsaunders/appkit-ui";
import {
  ChevronDown,
  ChevronRight,
  Plus,
  RefreshCw,
  SlidersHorizontal,
  Sparkles,
} from "lucide-react";
import { useState } from "react";
import { t, tn } from "../../i18n";
import type { EtherPick, NotShown, PageRow, PageSource } from "../../lib/pages";

/** One row type Ether may use on its own, and whether it's on. */
export interface RotationType {
  source: PageSource;
  on: boolean;
  /** One of the page's own rows uses this type. */
  onPage: boolean;
}

/** A hidden page row that isn't a whole row type (a genre, a collection…). */
export interface RotationOff {
  row: PageRow;
  title: string;
}

export function RotationSection({
  curated,
  editingForViewer,
  waiting,
  picksOn,
  picks,
  types,
  off,
  canAdd,
  onEditRow,
  onPreviewAs,
  onPreviewAt,
  previewAsLabel,
  previewAtLabel,
  onPicks,
  onType,
  onAllowRow,
  onAddPick,
}: {
  curated: boolean;
  /** Editing for one viewer: Ether's personal rows are set for everyone. */
  editingForViewer: boolean;
  waiting: NotShown[];
  picksOn: boolean;
  picks: EtherPick[];
  types: RotationType[];
  off: RotationOff[];
  canAdd: (kind: string) => boolean;
  onEditRow: (rowId: string) => void;
  onPreviewAs: (viewer: number) => void;
  onPreviewAt: (at: string) => void;
  previewAsLabel: (viewer: number) => string;
  previewAtLabel: (at: string) => string;
  onPicks: (on: boolean) => void;
  onType: (kind: string, on: boolean) => void;
  onAllowRow: (rowId: string) => void;
  onAddPick: (kind: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const onCount = types.filter((x) => x.on).length;
  const locked = editingForViewer;
  return (
    <section className="space-y-3 rounded-xl border border-border p-4">
      <header className="flex items-start gap-2">
        <RefreshCw size={15} className="mt-1 text-primary" />
        <div>
          <h3 className="text-base font-semibold text-fg">{t("In rotation")}</h3>
          <p className="text-xs text-fg-muted">
            {curated
              ? t("Rows on this page that aren't showing right now, and why.")
              : t(
                  "Rows Ether can use on this page but isn't showing right now. Remove a row to take it out of rotation; add it again with +.",
                )}
          </p>
        </div>
      </header>

      {waiting.length ? (
        <div className="space-y-0.5">
          {waiting.map((n, i) => (
            <div
              key={`${n.row ?? n.title}-${i}`}
              className="flex flex-wrap items-center gap-2 rounded-lg px-2 py-1.5 hover:bg-surface"
            >
              {n.row ? (
                <button
                  type="button"
                  className="font-medium text-fg hover:underline"
                  onClick={() => onEditRow(n.row!)}
                >
                  {n.title}
                </button>
              ) : (
                <span className="font-medium text-fg">{n.title}</span>
              )}
              <span className="text-xs text-fg-muted">{n.reason}</span>
              <span className="ml-auto flex gap-1">
                {n.previewAs ? (
                  <Button
                    variant="ghost"
                    size="sm"
                    className="h-7 px-2 text-xs"
                    onClick={() => onPreviewAs(n.previewAs!)}
                  >
                    {t("Preview as {viewer} ›", { viewer: previewAsLabel(n.previewAs) })}
                  </Button>
                ) : null}
                {n.previewAt ? (
                  <Button
                    variant="ghost"
                    size="sm"
                    className="h-7 px-2 text-xs"
                    onClick={() => onPreviewAt(n.previewAt!)}
                  >
                    {t("Preview at {when} ›", { when: previewAtLabel(n.previewAt) })}
                  </Button>
                ) : null}
                {n.row ? (
                  <Button
                    variant="ghost"
                    size="sm"
                    className="h-7 gap-1 px-2 text-xs"
                    onClick={() => onEditRow(n.row!)}
                    aria-label={t("Edit {row}", { row: n.title })}
                  >
                    <SlidersHorizontal size={13} /> {t("Edit")}
                  </Button>
                ) : null}
              </span>
            </div>
          ))}
        </div>
      ) : (
        <p className="px-2 text-sm text-fg-muted">
          {t("Every row of this page is showing right now.")}
        </p>
      )}

      {curated ? null : (
        <div className="rounded-lg border border-border bg-surface/40 p-3">
          <div className="flex items-start gap-3">
            <Sparkles size={15} className="mt-0.5 text-primary" />
            <div className="flex-1">
              <div className="font-medium text-fg">{t("Ether's personal rows")}</div>
              <p className="text-xs text-fg-muted">
                {picksOn
                  ? t(
                      "Ether adds rows made for each viewer, from the row types below, when the page has room.",
                    )
                  : t("Off: Ether only uses the rows you put on this page.")}
              </p>
            </div>
            <Switch
              aria-label={t("Ether's personal rows")}
              checked={picksOn}
              disabled={locked}
              onChange={(e) => onPicks(e.currentTarget.checked)}
            />
          </div>
          {locked ? (
            <p className="mt-2 text-xs text-fg-muted">
              {t("Ether's personal rows are set for everyone. Edit for Everyone to change them.")}
            </p>
          ) : null}

          {picksOn && picks.length ? (
            <div className="mt-3 space-y-0.5">
              <div className="px-2 text-xs font-medium uppercase tracking-wide text-fg-subtle">
                {t("Next up when there's room")}
              </div>
              {picks.map((p) => (
                <div
                  key={p.kind + p.title}
                  className="flex flex-wrap items-center gap-2 rounded-lg px-2 py-1.5 hover:bg-surface"
                >
                  <span className="font-medium text-fg">{p.title}</span>
                  <span className="text-xs text-fg-muted">{p.why}</span>
                  {canAdd(p.kind) && !locked ? (
                    <span className="ml-auto flex gap-1">
                      <Button
                        variant="ghost"
                        size="sm"
                        className="h-7 gap-1 px-2 text-xs"
                        onClick={() => onAddPick(p.kind)}
                      >
                        <Plus size={13} /> {t("Always show")}
                      </Button>
                    </span>
                  ) : null}
                </div>
              ))}
            </div>
          ) : null}

          {picksOn && types.length ? (
            <div className="mt-3">
              <button
                type="button"
                aria-expanded={open}
                onClick={() => setOpen(!open)}
                className="flex items-center gap-1 px-2 text-sm text-fg hover:underline"
              >
                {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                {t("{on} of {total} row types on", { on: onCount, total: types.length })}
                {off.length ? (
                  <span className="text-fg-muted">
                    {" · "}
                    {tn(off.length, "{count} more row off", "{count} more rows off")}
                  </span>
                ) : null}
              </button>
              {open ? (
                <div className="mt-2 grid gap-1 sm:grid-cols-2">
                  {types.map((x) => (
                    <label
                      key={x.source.kind}
                      className={cn(
                        "flex items-start gap-2 rounded-lg px-2 py-1.5 hover:bg-surface",
                        locked ? "opacity-60" : "cursor-pointer",
                      )}
                    >
                      <Checkbox
                        checked={x.on}
                        disabled={locked}
                        onChange={(e) => onType(x.source.kind, e.currentTarget.checked)}
                      />
                      <span>
                        <span className="text-sm text-fg">{x.source.title}</span>
                        {x.onPage ? (
                          <Badge variant="outline" className="ml-2 font-normal">
                            {t("on the page")}
                          </Badge>
                        ) : null}
                        <span className="block text-xs text-fg-muted">{x.source.description}</span>
                      </span>
                    </label>
                  ))}
                  {off.map((o) => (
                    <label
                      key={o.row.id}
                      className={cn(
                        "flex items-start gap-2 rounded-lg px-2 py-1.5 hover:bg-surface",
                        locked ? "opacity-60" : "cursor-pointer",
                      )}
                    >
                      <Checkbox
                        checked={false}
                        disabled={locked}
                        onChange={(e) => e.currentTarget.checked && onAllowRow(o.row.id)}
                      />
                      <span>
                        <span className="text-sm text-fg">{o.title}</span>
                        <span className="block text-xs text-fg-muted">
                          {t("Off for this page. Tick it to let Ether use it again.")}
                        </span>
                      </span>
                    </label>
                  ))}
                </div>
              ) : null}
            </div>
          ) : null}
        </div>
      )}
    </section>
  );
}
