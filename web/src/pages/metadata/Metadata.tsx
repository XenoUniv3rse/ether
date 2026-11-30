import { useRouteTab } from "../../components/layout";
import { ArtworkSettings } from "./Artwork";
import { EpisodeOrders } from "./EpisodeOrder";
import { ManualTitles } from "./ManualTitles";
import { RatingSources } from "./Ratings";
const TABS = [
  { key: "artwork" },
  { key: "ratings" },
  { key: "episodes" },
  { key: "manual-titles" },
] as const;
export default function Metadata() {
  const tab = useRouteTab(TABS);
  if (tab === "ratings") return <RatingSources accountOnIntegrations />;
  if (tab === "manual-titles") return <ManualTitles />;
  if (tab === "episodes") return <EpisodeOrders />;
  return <ArtworkSettings />;
}
