import { Button, Select, Spinner } from "@braedonsaunders/appkit-ui";
import { FileVideo, Folder } from "lucide-react";
import { useState } from "react";
import { ErrorPanel } from "../../../components/feedback";
import { t } from "../../../i18n";
import { apiFetch } from "../../../lib/api";
import { useAsync } from "../../../lib/hooks";
import type { AttachedSource, ManualTitleSeed } from "./CreateTitleDrawer";
import { FixMatchDrawer } from "./TitleMetadataActions";

export type FolderSelection = { plugin: string; root: string; path: string; directory: boolean };
type Root = { plugin: string; name: string; root: string };
type FileEntry = { name: string; path: string; directory: boolean; source?: AttachedSource };
type Page = { items: FileEntry[]; next?: string };

export function UnmatchedFiles({
  attachedFiles,
  onCreate,
  onMatch,
  onPreview,
  initialFolder,
}: {
  attachedFiles: string[];
  onCreate?: (seed: ManualTitleSeed) => void;
  onMatch?: (key: string) => void;
  onPreview?: (files: AttachedSource[]) => void;
  initialFolder?: FolderSelection;
}) {
  const roots = useAsync(
    (signal) => apiFetch<Root[]>("/metadata/manual-files", { method: "POST", signal }),
    [],
  );
  if (roots.loading) return <Spinner label={t("Loading…")} />;
  if (roots.error) return <ErrorPanel error={roots.error} onRetry={() => void roots.reload()} />;
  if (!roots.data?.length)
    return <p className="text-sm text-fg-muted">{t("No granted folders")}</p>;
  return (
    <FolderFiles
      roots={roots.data}
      attachedFiles={attachedFiles}
      onCreate={onCreate}
      onMatch={onMatch}
      onPreview={onPreview}
      initialFolder={initialFolder}
    />
  );
}

function FolderFiles({
  roots,
  attachedFiles,
  onCreate,
  onMatch,
  onPreview,
  initialFolder,
}: {
  roots: Root[];
  attachedFiles: string[];
  onCreate?: (seed: ManualTitleSeed) => void;
  onMatch?: (key: string) => void;
  onPreview?: (files: AttachedSource[]) => void;
  initialFolder?: FolderSelection;
}) {
  const [match, setMatch] = useState<ManualTitleSeed>();
  const [rootIndex, setRootIndex] = useState(() =>
    Math.max(
      0,
      roots.findIndex(
        (root) => root.plugin === initialFolder?.plugin && root.root === initialFolder.root,
      ),
    ),
  );
  const [folders, setFolders] = useState<FileEntry[]>(() => {
    const parts = initialFolder?.path.split(/[\\/]/).filter(Boolean) ?? [];
    if (!initialFolder?.directory) parts.pop();
    return parts.map((name, i) => ({
      name,
      path: parts.slice(0, i + 1).join("/"),
      directory: true,
    }));
  });
  const [selected, setSelected] = useState<string[]>([]);
  const [cursor, setCursor] = useState("");
  const root = roots[rootIndex] ?? roots[0]!;
  const path = folders.at(-1)?.path ?? "";
  const params = new URLSearchParams({ plugin: root.plugin, root: root.root, path, cursor });
  const files = useAsync(
    (signal) => apiFetch<Page>(`/metadata/manual-files?${params}`, { method: "POST", signal }),
    [params.toString()],
  );
  const items =
    files.data?.items.filter(
      (item) => item.source == null || !attachedFiles.includes(item.source.ref),
    ) ?? [];
  const selection = (filePath: string, directory: boolean): FolderSelection => ({
    plugin: root.plugin,
    root: root.root,
    path: filePath,
    directory,
  });
  const filesToPreview = items.flatMap((item) =>
    item.source && selected.includes(item.path) ? [item.source] : [],
  );
  return (
    <div className="grid gap-3">
      <label className="grid max-w-lg gap-1 text-sm">
        {t("Folder")}
        <Select
          value={String(rootIndex)}
          onChange={(event) => {
            setRootIndex(Number(event.target.value));
            setFolders([]);
            setCursor("");
            setSelected([]);
          }}
        >
          {roots.map((value, i) => (
            <option key={`${value.plugin}:${value.root}`} value={i}>
              {value.name} · {value.root}
            </option>
          ))}
        </Select>
      </label>
      {folders.length ? (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="justify-self-start"
          onClick={() => {
            setFolders((old) => old.slice(0, -1));
            setCursor("");
            setSelected([]);
          }}
        >
          {t("Back")}
        </Button>
      ) : null}
      {path ? <p className="break-all text-sm text-fg-muted">{path}</p> : null}
      {onCreate ? (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="justify-self-start"
          onClick={() =>
            onCreate({ type: "show", title: folders.at(-1)?.name, folder: selection(path, true) })
          }
        >
          {t("Create show from this folder")}
        </Button>
      ) : null}
      {files.loading ? (
        <Spinner label={t("Loading…")} />
      ) : files.error ? (
        <ErrorPanel
          error={files.error}
          onRetry={() => (cursor ? setCursor("") : void files.reload())}
        />
      ) : (
        <>
          {items.length ? (
            <ul className="divide-y divide-border rounded-lg border border-border">
              {items.map((item) => (
                <li
                  key={item.path}
                  className="flex flex-wrap items-center justify-between gap-2 p-3"
                >
                  <span className="flex min-w-0 items-center gap-2">
                    {item.directory ? <Folder size={16} /> : <FileVideo size={16} />}
                    <span className="break-all">{item.name}</span>
                  </span>
                  {item.directory ? (
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        setFolders([...folders, item]);
                        setCursor("");
                        setSelected([]);
                      }}
                    >
                      {t("Open folder")}
                    </Button>
                  ) : onPreview ? (
                    <input
                      type="checkbox"
                      aria-label={item.name}
                      checked={selected.includes(item.path)}
                      onChange={(e) =>
                        setSelected((old) =>
                          e.target.checked
                            ? [...old, item.path]
                            : old.filter((path) => path !== item.path),
                        )
                      }
                    />
                  ) : (
                    <div className="flex flex-wrap gap-1">
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        onClick={() =>
                          setMatch({
                            folder: selection(item.path, false),
                            source: item.source,
                            title: item.name.replace(/\.[^.]+$/, ""),
                          })
                        }
                      >
                        {t("Fix match")}
                      </Button>
                      <Button
                        type="button"
                        size="sm"
                        variant="outline"
                        onClick={() =>
                          onCreate?.({
                            folder: selection(item.path, false),
                            source: item.source,
                            title: item.name.replace(/\.[^.]+$/, ""),
                          })
                        }
                      >
                        {t("Create title from this file")}
                      </Button>
                    </div>
                  )}
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-sm text-fg-muted">{t("No unmatched files on this page")}</p>
          )}
          {onPreview && items.some((item) => item.source) ? (
            <div className="flex flex-wrap gap-2">
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={() =>
                  setSelected(items.filter((item) => item.source).map((item) => item.path))
                }
              >
                {t("Select page")}
              </Button>
              <Button
                type="button"
                size="sm"
                disabled={!filesToPreview.length}
                onClick={() => onPreview(filesToPreview)}
              >
                {t("Preview episodes")}
              </Button>
            </div>
          ) : null}
          {files.data?.next ? (
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="justify-self-end"
              onClick={() => {
                setSelected([]);
                const next = files.data?.next;
                if (next === cursor) void files.reload();
                else setCursor(next ?? "");
              }}
            >
              {t("Next page")}
            </Button>
          ) : null}
        </>
      )}
      {match?.source ? (
        <FixMatchDrawer
          title={{ key: "", type: "movie", title: match.title ?? "" }}
          path="/metadata/manual-files"
          file={match.source}
          onClose={() => setMatch(undefined)}
          onMatch={(key) => {
            onMatch?.(key);
            files.setData((page) => ({
              items: (page?.items ?? []).filter((item) => item.source?.ref !== match.source?.ref),
              next: page?.next,
            }));
          }}
          onCreate={(title, year) => {
            onCreate?.({ ...match, title, year });
            setMatch(undefined);
          }}
        />
      ) : null}
    </div>
  );
}
