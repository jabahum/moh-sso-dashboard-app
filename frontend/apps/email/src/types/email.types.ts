export type EmailAddress = {
  name?: string;
  email: string;
};

export type EmailAttachment = {
  file_name: string;
  content_type?: string;
  path?: string;
  data_base64?: string;
  content_id?: string;
  inline?: boolean;
};

/** An attachment sent with a new email: the file's bytes, base64-encoded. */
export type EmailAttachmentInput = Omit<EmailAttachment, "path">;

/**
 * An email written in the admin console. The portal sets the sender, reply-to
 * address, headers and metadata itself.
 */
export type SendEmailRequest = {
  to?: EmailAddress[];
  to_groups?: string[];
  to_group_paths?: string[];
  to_health_contexts?: string[];
  include_health_context_descendants?: boolean;
  cc?: EmailAddress[];
  bcc?: EmailAddress[];
  subject: string;
  text_body?: string;
  html_body?: string;
  template_name?: string;
  template_data?: Record<string, unknown>;
  attachments?: EmailAttachmentInput[];
  scheduled_at?: string;
};

export type SendEmailResponse = {
  message: string;
  /** How many people the email was sent or queued for. */
  recipient_count?: number;
};

export type EmailRecipientPreviewRequest = {
  to_groups?: string[];
  to_group_paths?: string[];
  to_health_contexts?: string[];
  include_health_context_descendants?: boolean;
};

export type EmailRecipientPreviewResponse = {
  recipient_count: number;
  recipients?: EmailAddress[];
};

export type EmailStatus = "PENDING" | "PROCESSING" | "SENT" | "FAILED" | "RETRYING" | "CANCELLED";

export type EmailMessage = {
  id?: string;
  from?: EmailAddress;
  to?: EmailAddress[];
  cc?: EmailAddress[];
  bcc?: EmailAddress[];
  reply_to?: EmailAddress[];
  subject?: string;
  text_body?: string;
  html_body?: string;
  template_name?: string;
  template_data?: Record<string, unknown>;
  attachments?: EmailAttachment[];
  headers?: Record<string, string>;
  metadata?: Record<string, string>;
  scheduled_at?: string | null;
  attachment_count?: number;
  /** The email carries a private link; its body is not shown. */
  content_hidden?: boolean;
};

export type EmailOutboxItemResponse = {
  id: string;
  tenant_id?: string | null;
  message_id?: string | null;
  message: EmailMessage;
  status: EmailStatus | string;
  attempts: number;
  max_attempts: number;
  last_error?: string | null;
  scheduled_at?: string | null;
  locked_at?: string | null;
  sent_at?: string | null;
  created_at: string;
  updated_at: string;
};

export type EmailOutboxItem = {
  id: string;
  tenant_id?: string | null;
  message_id?: string | null;
  message: EmailMessage;
  status: EmailStatus | string;
  attempts: number;
  max_attempts: number;
  last_error?: string | null;
  scheduled_at?: string | null;
  locked_at?: string | null;
  sent_at?: string | null;
  created_at: string;
  updated_at: string;
};

export type EmailListParams = {
  limit?: number;
  offset?: number;
};

export type EmailListByStatusParams = EmailListParams & {
  status: EmailStatus | string;
};
