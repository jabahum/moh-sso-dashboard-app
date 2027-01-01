import { Button, Stack, Tag } from "@carbon/react";
import { ArrowRight } from "@carbon/react/icons";
import { formatCodeLabel, formatDateTime } from "@moh-sso/framework";

import type { EmailOutboxItem } from "../../types";
import "./email-outbox-details.scss";

type Props = {
  email: EmailOutboxItem;
  /** Opens the notification this email was sent for, in Notification deliveries. */
  onOpenNotification?: (notificationId: string) => void;
};

function formatJson(value?: Record<string, unknown> | null) {
  if (!value) return "—";

  try {
    return JSON.stringify(value, null, 2);
  } catch {
    return "Unable to display JSON data.";
  }
}

function getRecipients(email?: EmailOutboxItem | null) {
  return email?.message?.to?.map((recipient) => recipient.email).join(", ") || "—";
}

function getCcRecipients(email?: EmailOutboxItem | null) {
  return email?.message?.cc?.map((recipient) => recipient.email).join(", ") || "—";
}

function getBccRecipients(email?: EmailOutboxItem | null) {
  return email?.message?.bcc?.map((recipient) => recipient.email).join(", ") || "—";
}

function getSubject(email?: EmailOutboxItem | null) {
  return email?.message?.subject || "—";
}

function getBody(email?: EmailOutboxItem | null) {
  if (email?.message?.content_hidden) {
    return "Hidden: this email carries a private link for its recipient only.";
  }
  return email?.message?.html_body || email?.message?.text_body || "No message body available.";
}

function DetailItem({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="email-details__item">
      <dt className="email-details__label">{label}</dt>
      <dd className="email-details__value">{children}</dd>
    </div>
  );
}

export function EmailDetailsContent({ email, onOpenNotification }: Props) {
  const notificationId = email.message?.metadata?.notification_id;

  return (
    <Stack gap={5}>
      <dl className="email-details">
        <DetailItem label="Subject">{getSubject(email)}</DetailItem>

        <DetailItem label="To">{getRecipients(email)}</DetailItem>

        {email.message?.cc?.length ? (
          <DetailItem label="CC">{getCcRecipients(email)}</DetailItem>
        ) : null}

        {email.message?.bcc?.length ? (
          <DetailItem label="BCC">{getBccRecipients(email)}</DetailItem>
        ) : null}

        <DetailItem label="Sent by">
          {notificationId ? "A notification" : "Send email or a portal process"}
        </DetailItem>

        <DetailItem label="Status">
          <Tag type={getStatusTagType(email.status)}>{formatCodeLabel(email.status)}</Tag>
        </DetailItem>

        <DetailItem label="Attempts">
          {email.attempts ?? 0}/{email.max_attempts ?? "—"}
        </DetailItem>

        <DetailItem label="Scheduled at">{formatDateTime(email.scheduled_at)}</DetailItem>

        <DetailItem label="Locked at">{formatDateTime(email.locked_at)}</DetailItem>

        <DetailItem label="Sent at">{formatDateTime(email.sent_at)}</DetailItem>

        <DetailItem label="Created at">{formatDateTime(email.created_at)}</DetailItem>

        <DetailItem label="Updated at">{formatDateTime(email.updated_at)}</DetailItem>

        {email.message?.template_name ? (
          <DetailItem label="Template">
            <Tag type="blue">{email.message.template_name}</Tag>
          </DetailItem>
        ) : null}
      </dl>

      {notificationId ? (
        <section className="email-details__section" aria-label="Notification">
          <h4 className="email-details__section-title">Notification</h4>
          <p className="email-details__note">
            This email is the email channel of a notification. Its in-app, SMS and other deliveries
            are listed with it in Notification deliveries.
          </p>
          {onOpenNotification ? (
            <div>
              <Button
                kind="tertiary"
                size="sm"
                renderIcon={ArrowRight}
                onClick={() => onOpenNotification(notificationId)}
              >
                View the notification's deliveries
              </Button>
            </div>
          ) : null}
        </section>
      ) : null}

      {email.message?.template_data ? (
        <section className="email-details__section">
          <h4 className="email-details__section-title">Template data</h4>
          <pre className="email-details__json">{formatJson(email.message.template_data)}</pre>
        </section>
      ) : null}

      {email.last_error && (
        <section className="email-details__section">
          <h4 className="email-details__section-title">Last error</h4>
          <pre className="email-outbox-page__error">{email.last_error}</pre>
        </section>
      )}

      {email.message?.attachments?.length ? (
        <section className="email-details__section">
          <h4 className="email-details__section-title">Attachments</h4>

          <ul className="email-details__attachments">
            {email.message.attachments.map((attachment, index) => (
              <li key={`${attachment.file_name}-${index}`}>
                <strong>{attachment.file_name || "Attachment"}</strong>
                {attachment.content_type ? <span> · {attachment.content_type}</span> : null}
                {attachment.inline ? <span> · inline</span> : null}
                {attachment.content_id ? <span> · cid:{attachment.content_id}</span> : null}
                {attachment.path ? <div>{attachment.path}</div> : null}
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      <section className="email-details__section">
        <h4 className="email-details__section-title">Message</h4>
        <pre className="email-outbox-page__body">{getBody(email)}</pre>
      </section>
    </Stack>
  );
}

function getStatusTagType(status?: string) {
  switch (status) {
    case "SENT":
      return "green";
    case "FAILED":
      return "red";
    case "PROCESSING":
      return "blue";
    case "RETRYING":
      return "magenta";
    case "CANCELLED":
      return "warm-gray";
    case "PENDING":
      return "gray";
    default:
      return "cool-gray";
  }
}
