import { useEffect } from "react";
import { useToast } from "@moh-sso/ui";

// The event that reportError from @moh-sso/config (and @moh-sso/framework)
// dispatches. Named here rather than imported, because the shell builds against
// the released packages.
const PORTAL_ERROR_EVENT = "moh-sso:error";

type ReportedError = {
  message?: string;
  title?: string;
  requestId?: string;
  notify?: boolean;
};

/** Shows errors that the shell and its modules report, as error toasts. */
export function ReportedErrorToasts() {
  const toast = useToast();
  useEffect(() => {
    const show = (event: Event) => {
      const report = (event as CustomEvent<ReportedError | undefined>).detail;
      if (!report || report.notify === false) return;
      toast.show({
        kind: "error",
        title: report.title ?? "Something went wrong",
        subtitle: report.requestId
          ? `${report.message ?? ""} (reference ${report.requestId})`.trim()
          : report.message,
        timeout: 8000,
      });
    };
    window.addEventListener(PORTAL_ERROR_EVENT, show);
    return () => window.removeEventListener(PORTAL_ERROR_EVENT, show);
    // Subscribe once: useToast returns a new object each render, but the first
    // one stays valid, since the provider's push only uses state setters and refs.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  return null;
}
