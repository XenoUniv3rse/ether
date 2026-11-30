import { useEffect, useState, type ReactNode } from "react";
import { apiBlob, imageNeedsFetch } from "../lib/api";

export function PluginIcon({
  src,
  fallback,
  size,
  className,
}: {
  src?: string;
  fallback: ReactNode;
  size?: number;
  className: string;
}) {
  const validSrc = src && /^(https?:|data:image\/|\/)/i.test(src) ? src : undefined;
  // Only package icon routes need owner credentials. Other logos are image URLs.
  const needsFetch =
    Boolean(validSrc && /^\/ether\/api\/plugins\/[\w:.-]+\/icon\?/.test(validSrc)) &&
    imageNeedsFetch(validSrc);
  const [failed, setFailed] = useState<string>();
  const [loaded, setLoaded] = useState<{ src: string; url: string }>();

  useEffect(() => {
    if (!validSrc || !needsFetch) return;
    const controller = new AbortController();
    let created: string | undefined;
    void apiBlob(validSrc, controller.signal)
      .then((blob) => {
        if (!controller.signal.aborted) {
          created = URL.createObjectURL(blob);
          setLoaded({ src: validSrc, url: created });
        }
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(validSrc);
      });
    return () => {
      controller.abort();
      if (created) URL.revokeObjectURL(created);
    };
  }, [needsFetch, validSrc]);

  const resolved = !validSrc
    ? undefined
    : needsFetch
      ? loaded?.src === validSrc
        ? loaded.url
        : undefined
      : validSrc;

  if (!resolved || failed === validSrc) return fallback;
  return (
    <img
      src={resolved}
      alt=""
      aria-hidden
      width={size}
      height={size}
      className={className}
      onError={() => setFailed(validSrc)}
    />
  );
}
