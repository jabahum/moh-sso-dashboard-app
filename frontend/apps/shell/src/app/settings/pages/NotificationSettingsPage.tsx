import { useEffect, useState } from "react";
import { Button, Checkbox, InlineNotification, TextInput, Tile } from "@carbon/react";
import { Notification, Save } from "@carbon/react/icons";

import {
  type PhoneVerificationSent,
  useConfirmPhoneVerificationCodeMutation,
  useGetNotificationPreferencesQuery,
  useSendPhoneVerificationCodeMutation,
  useUpdateNotificationPreferencesMutation,
} from "@/app/api/notifications.api";

function apiErrorMessage(error: unknown): string | undefined {
  const data = (error as { data?: { error?: { message?: unknown }; message?: unknown } })?.data;
  if (typeof data?.error?.message === "string") return data.error.message;
  if (typeof data?.message === "string") return data.message;
  return undefined;
}

export default function NotificationSettingsPage() {
  const { data: notificationPreferences, isLoading: preferencesLoading } =
    useGetNotificationPreferencesQuery();
  const [updateNotificationPreferences, { isLoading: preferencesSaving, error: preferencesError }] =
    useUpdateNotificationPreferencesMutation();
  const [emailEnabled, setEmailEnabled] = useState(true);
  const [smsEnabled, setSmsEnabled] = useState(false);
  const [phoneNumber, setPhoneNumber] = useState("");
  const [quietHoursStart, setQuietHoursStart] = useState("");
  const [quietHoursEnd, setQuietHoursEnd] = useState("");
  const [saved, setSaved] = useState(false);
  const [
    sendPhoneVerificationCode,
    { isLoading: codeSending, error: sendError, reset: resetSend },
  ] = useSendPhoneVerificationCodeMutation();
  const [confirmPhoneVerificationCode, { isLoading: codeChecking, error: confirmError }] =
    useConfirmPhoneVerificationCodeMutation();
  const [codeSent, setCodeSent] = useState<PhoneVerificationSent | null>(null);
  const [code, setCode] = useState("");
  const [now, setNow] = useState(() => Date.now());

  // Tick while waiting to allow a resend, so the button enables on time.
  useEffect(() => {
    if (!codeSent) return;
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [codeSent]);

  const savedPhone = notificationPreferences?.phone_number ?? "";
  const phoneVerified = Boolean(notificationPreferences?.phone_verified);
  // Older servers do not send the flag; they did not require verification.
  const verificationRequired = Boolean(
    (notificationPreferences as { phone_verification_required?: boolean } | undefined)
      ?.phone_verification_required,
  );
  const phoneEdited = phoneNumber.trim() !== savedPhone.trim();
  const resendWait = codeSent
    ? Math.max(0, Math.ceil((Date.parse(codeSent.resend_after) - now) / 1000))
    : 0;

  const sendCode = async () => {
    try {
      setCodeSent(await sendPhoneVerificationCode().unwrap());
      setCode("");
    } catch {
      // The error is shown below.
    }
  };

  const confirmCode = async () => {
    try {
      await confirmPhoneVerificationCode({ code: code.trim() }).unwrap();
      setCodeSent(null);
      setCode("");
      resetSend();
    } catch {
      // The error is shown below.
    }
  };

  useEffect(() => {
    if (!notificationPreferences) {
      return;
    }

    setEmailEnabled(notificationPreferences.email_enabled);
    setSmsEnabled(notificationPreferences.sms_enabled);
    setPhoneNumber(notificationPreferences.phone_number ?? "");
    setQuietHoursStart(notificationPreferences.quiet_hours_start ?? "");
    setQuietHoursEnd(notificationPreferences.quiet_hours_end ?? "");
  }, [notificationPreferences]);

  const saveNotificationPreferences = async () => {
    setSaved(false);
    await updateNotificationPreferences({
      email_enabled: emailEnabled,
      sms_enabled: smsEnabled,
      phone_number: phoneNumber,
      quiet_hours_start: quietHoursStart,
      quiet_hours_end: quietHoursEnd,
    }).unwrap();
    setSaved(true);
  };

  return (
    <div className="settings-page">
      <div className="settings-page__header">
        <h2>Notification preferences</h2>
        <p className="settings-page__description">
          Choose how the portal should contact you for operational, system, and announcement
          messages.
        </p>
      </div>

      <Tile className="settings-card">
        <div className="settings-card__heading">
          <Notification size={20} />
          <h3>Delivery channels</h3>
        </div>

        <p className="settings-card__text">
          Email and SMS preferences are used by announcements and notification delivery workflows.
        </p>

        <div className="settings-toggle-list">
          <Checkbox
            id="settings-notification-email-enabled"
            labelText="Email notifications"
            checked={emailEnabled}
            disabled={preferencesLoading || preferencesSaving}
            onChange={(_, { checked }) => setEmailEnabled(checked)}
          />

          <Checkbox
            id="settings-notification-sms-enabled"
            labelText="SMS notifications"
            checked={smsEnabled}
            disabled={preferencesLoading || preferencesSaving}
            onChange={(_, { checked }) => setSmsEnabled(checked)}
          />

          <TextInput
            id="settings-notification-phone-number"
            labelText="Mobile number"
            placeholder="+256..."
            value={phoneNumber}
            disabled={preferencesLoading || preferencesSaving}
            onChange={(event) => setPhoneNumber(event.target.value)}
          />

          <div className="settings-form-grid">
            <TextInput
              id="settings-notification-quiet-hours-start"
              labelText="Quiet hours start"
              placeholder="22:00"
              value={quietHoursStart}
              disabled={preferencesLoading || preferencesSaving}
              onChange={(event) => setQuietHoursStart(event.target.value)}
            />

            <TextInput
              id="settings-notification-quiet-hours-end"
              labelText="Quiet hours end"
              placeholder="06:00"
              value={quietHoursEnd}
              disabled={preferencesLoading || preferencesSaving}
              onChange={(event) => setQuietHoursEnd(event.target.value)}
            />
          </div>
          <p className="settings-card__text" id="settings-notification-quiet-hours-help">
            Emails that arrive during your quiet hours wait until they end. Urgent security alerts
            still arrive straight away. Times are in East Africa Time.
          </p>

          {savedPhone && !phoneEdited && phoneVerified ? (
            <InlineNotification
              kind="success"
              lowContrast
              hideCloseButton
              title="Phone verified"
              subtitle="Announcement and notification SMS can reach this number."
            />
          ) : null}

          {savedPhone && phoneEdited ? (
            <InlineNotification
              kind="info"
              lowContrast
              hideCloseButton
              title="Save to change your number"
              subtitle="A new number needs verifying before SMS reaches it."
            />
          ) : null}

          {savedPhone && !phoneEdited && !phoneVerified ? (
            <div className="settings-phone-verification" aria-live="polite">
              <InlineNotification
                kind={verificationRequired ? "warning" : "info"}
                lowContrast
                hideCloseButton
                title={
                  verificationRequired ? "Verify your number to get SMS" : "Verify your number"
                }
                subtitle={
                  codeSent
                    ? `We sent a 6-digit code to ${codeSent.sent_to}. It expires in 10 minutes.`
                    : verificationRequired
                      ? "We will send a 6-digit code to this number. Until you verify it, messages reach you by email only."
                      : "Optional: we will send a 6-digit code to confirm this number is yours."
                }
              />

              {codeSent ? (
                <div className="settings-form-grid">
                  <TextInput
                    id="settings-notification-phone-code"
                    labelText="Verification code"
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    maxLength={6}
                    value={code}
                    disabled={codeChecking}
                    onChange={(event) => setCode(event.target.value.replace(/\D/g, ""))}
                  />
                </div>
              ) : null}

              <div className="settings-card__actions">
                {codeSent ? (
                  <Button
                    kind="primary"
                    size="sm"
                    disabled={code.length !== 6 || codeChecking}
                    onClick={confirmCode}
                  >
                    Verify
                  </Button>
                ) : null}
                <Button
                  kind={codeSent ? "ghost" : "secondary"}
                  size="sm"
                  disabled={codeSending || resendWait > 0}
                  onClick={sendCode}
                >
                  {codeSent
                    ? resendWait > 0
                      ? `Send a new code in ${resendWait}s`
                      : "Send a new code"
                    : "Send code"}
                </Button>
              </div>

              {sendError || confirmError ? (
                <InlineNotification
                  kind="error"
                  lowContrast
                  title={sendError ? "Code not sent" : "Not verified"}
                  subtitle={
                    apiErrorMessage(sendError ?? confirmError) ?? "Something went wrong; try again."
                  }
                />
              ) : null}
            </div>
          ) : null}

          {preferencesError ? (
            <InlineNotification
              kind="error"
              lowContrast
              title="Unable to save preferences"
              subtitle="Check the phone number and quiet hours format, then try again."
            />
          ) : null}

          {saved ? (
            <InlineNotification
              kind="success"
              lowContrast
              hideCloseButton
              title="Preferences saved"
              subtitle="Your notification preferences were updated."
            />
          ) : null}
        </div>

        <div className="settings-card__actions">
          <Button
            kind="primary"
            renderIcon={Save}
            disabled={preferencesLoading || preferencesSaving}
            onClick={saveNotificationPreferences}
          >
            Save preferences
          </Button>
        </div>
      </Tile>
    </div>
  );
}
