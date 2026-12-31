import { useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { InlineLoading, Tile } from "@carbon/react";
import { CheckmarkFilled, WarningFilled } from "@carbon/react/icons";

import { useConfirmAccountRequestMutation } from "@/app/api";

import "./request-account.scss";

type Outcome = "confirming" | "confirmed" | "expired" | "failed";

/**
 * The link emailed to the address on an account request. Opening it confirms
 * the person owns the address; only then does the request reach reviewers.
 */
export default function ConfirmAccountRequestPage() {
  const [params] = useSearchParams();
  const token = params.get("token") ?? "";
  const [confirm] = useConfirmAccountRequestMutation();
  const [outcome, setOutcome] = useState<Outcome>(token ? "confirming" : "expired");
  // Once per page: the link works only once.
  const asked = useRef(false);

  useEffect(() => {
    if (!token || asked.current) return;
    asked.current = true;
    confirm(token)
      .unwrap()
      .then(() => setOutcome("confirmed"))
      .catch((err: { status?: number }) => setOutcome(err?.status === 410 ? "expired" : "failed"));
  }, [confirm, token]);

  return (
    <div className="request-account">
      <Tile className="request-account__card request-account__done">
        {outcome === "confirming" && <InlineLoading description="Confirming your request…" />}
        {outcome === "confirmed" && (
          <>
            <CheckmarkFilled size={32} className="request-account__done-icon" />
            <h1>Request confirmed</h1>
            <p>
              An administrator will review your request. Once it is approved, you will get an email
              with a link to set your password.
            </p>
            <p>
              You do not need to send another request. If you hear nothing within a week, contact
              your focal person.
            </p>
          </>
        )}
        {outcome === "expired" && (
          <>
            <WarningFilled size={32} className="request-account__done-icon--warning" />
            <h1>This link no longer works</h1>
            <p>
              It has expired, was already used, or a newer link was sent. If your request is not
              confirmed yet, send it again.
            </p>
            <Link to="/request-account">Request an account</Link>
          </>
        )}
        {outcome === "failed" && (
          <>
            <WarningFilled size={32} className="request-account__done-icon--warning" />
            <h1>Your request could not be confirmed</h1>
            <p>Something went wrong. Open the link from the email again in a few minutes.</p>
          </>
        )}
        {outcome !== "confirming" && outcome !== "expired" && (
          <Link to="/">Back to the portal</Link>
        )}
      </Tile>
    </div>
  );
}
