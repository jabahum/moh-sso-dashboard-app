import "./report-browser.scss";

type ReportBrowserConfig = { HEALTH_BI_BASE_URL?: string };

/** Report Browser is hosted separately; this is the page it is embedded from. */
export function reportBrowserUrl(): string {
  const config = (window as Window & { __APP_CONFIG__?: ReportBrowserConfig }).__APP_CONFIG__;
  const baseUrl =
    config?.HEALTH_BI_BASE_URL ||
    import.meta.env.VITE_HEALTH_BI_BASE_URL ||
    "https://dashboards.health.go.ug/report-browser";
  return `${baseUrl.replace(/\/$/, "")}/`;
}

const ReportBrowser = ({ src }: { src: string }) => (
  <div className="report-browser">
    <iframe
      src={src}
      title="Health Dashboard Report Browser"
      className="report-browser__frame"
      allowFullScreen
    />
  </div>
);

export default ReportBrowser;
