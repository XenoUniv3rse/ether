import { Button } from "@braedonsaunders/appkit-ui";
import { TriangleAlert } from "lucide-react";
import { t } from "../../i18n";
import type { Library } from "./api";

export function LibraryVisibilityWarning({
  library,
  disabled,
  onShowUnmatched,
}: {
  library: Library;
  disabled: boolean;
  onShowUnmatched: () => void;
}) {
  if (!library.noVisibleTitles) return null;
  return (
    <div className="flex flex-wrap items-center gap-2 rounded-lg border border-border bg-surface px-3 py-2.5">
      <p className="flex items-center gap-2 text-sm text-warning" role="status">
        <TriangleAlert size={15} className="shrink-0" aria-hidden />
        {t("Nothing in this library is visible")}
      </p>
      {library.visibilityDefault === "hide" && !library.rulesBroken && (
        <Button
          size="sm"
          variant="outline"
          className="h-auto min-h-8 max-w-full whitespace-normal text-left"
          onClick={onShowUnmatched}
          disabled={disabled}
        >
          {t("Show titles not matched above")}
        </Button>
      )}
    </div>
  );
}
