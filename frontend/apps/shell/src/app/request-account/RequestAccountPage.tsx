import { useState } from "react";
import { useSelector } from "react-redux";
import { Link } from "react-router-dom";
import {
  Button,
  Checkbox,
  ComboBox,
  Dropdown,
  Form,
  InlineLoading,
  InlineNotification,
  ProgressIndicator,
  ProgressStep,
  Stack,
  TextInput,
  Tile,
} from "@carbon/react";
import { ArrowLeft, ArrowRight, CheckmarkFilled, Send } from "@carbon/react/icons";
import { selectAuthenticated } from "@moh-sso/auth";

import { useGetAccountRequestChoicesQuery, useSubmitAccountRequestMutation } from "@/app/api";

import {
  aboutYouProblems,
  EMPTY_ANSWERS,
  hasProblems,
  IMPLEMENTING_PARTNER,
  organisationProblems,
  PARTNER_NOT_LISTED,
  submission,
  type AccountRequestAnswers,
  type Problems,
} from "./request-account-model";
import "./request-account.scss";

function apiMessage(err: unknown, fallback: string) {
  const data = (err as { data?: { error?: { message?: string } } })?.data;
  return data?.error?.message || fallback;
}

/**
 * The portal's account request form, with the questions of the Ministry's
 * earlier access form. Nothing is created until an administrator approves it.
 */
export default function RequestAccountPage() {
  const authenticated = useSelector(selectAuthenticated);
  const { data: choices, isLoading, isError } = useGetAccountRequestChoicesQuery();
  const [submit, { isLoading: sending }] = useSubmitAccountRequestMutation();

  const [step, setStep] = useState<0 | 1>(0);
  const [answers, setAnswers] = useState<AccountRequestAnswers>(EMPTY_ANSWERS);
  const [partnerChoice, setPartnerChoice] = useState<string | null>(null);
  const [problems, setProblems] = useState<Problems>({});
  const [failure, setFailure] = useState<string | null>(null);
  const [sent, setSent] = useState<null | { confirmEmail: boolean }>(null);
  // Hidden from people; a bot that fills it is ignored by the server.
  const [website, setWebsite] = useState("");

  const set = <K extends keyof AccountRequestAnswers>(
    field: K,
    value: AccountRequestAnswers[K],
  ) => {
    setAnswers((current) => ({ ...current, [field]: value }));
    setProblems((current) => ({ ...current, [field]: undefined }));
  };

  const isPartner = answers.organisationCategory === IMPLEMENTING_PARTNER;
  const typingOrganisation = !isPartner || partnerChoice === PARTNER_NOT_LISTED;

  const next = () => {
    const found = aboutYouProblems(answers, choices);
    setProblems(found);
    if (!hasProblems(found)) setStep(1);
  };

  const send = async () => {
    const found = organisationProblems(answers);
    setProblems(found);
    if (hasProblems(found)) return;
    setFailure(null);
    try {
      setSent(await submit({ ...submission(answers), website }).unwrap());
    } catch (err) {
      setFailure(
        apiMessage(err, "Your request could not be sent. Check your answers and try again."),
      );
    }
  };

  if (sent?.confirmEmail) {
    return (
      <div className="request-account">
        <Tile className="request-account__card request-account__done">
          <CheckmarkFilled size={32} className="request-account__done-icon" />
          <h1>Check your email</h1>
          <p>
            We sent a link to <strong>{answers.email.trim()}</strong>. Open it within 24 hours to
            confirm the request. It goes to an administrator only after you confirm.
          </p>
          <p>
            No email? Check your spam folder. If it is not there, send the request again: only the
            newest link works.
          </p>
          <Link to="/">Back to the portal</Link>
        </Tile>
      </div>
    );
  }

  if (sent) {
    return (
      <div className="request-account">
        <Tile className="request-account__card request-account__done">
          <CheckmarkFilled size={32} className="request-account__done-icon" />
          <h1>Request sent</h1>
          <p>
            An administrator will review your request. Once it is approved, you will get an email at{" "}
            <strong>{answers.email.trim()}</strong> with a link to set your password. Open it soon:
            the link expires after a few days.
          </p>
          <p>
            You do not need to send another request. If you hear nothing within a week, contact your
            focal person.
          </p>
          <Link to="/">Back to the portal</Link>
        </Tile>
      </div>
    );
  }

  return (
    <div className="request-account">
      <Tile className="request-account__card">
        <h1>Request a portal account</h1>
        <p className="request-account__lead">
          For staff of the Ministry of Health, government and partners who need the National Health
          Business Intelligence Portal. An administrator reviews every request before an account is
          created.
        </p>
        {authenticated && (
          <InlineNotification
            kind="info"
            lowContrast
            hideCloseButton
            title="You are already signed in"
            subtitle="To ask for another application, use Settings → Access requests."
          />
        )}

        <ProgressIndicator currentIndex={step} spaceEqually className="request-account__steps">
          <ProgressStep label="About you" />
          <ProgressStep label="Organisation and applications" />
        </ProgressIndicator>

        {isLoading ? (
          <InlineLoading description="Loading the form…" />
        ) : isError || !choices ? (
          <InlineNotification
            kind="error"
            lowContrast
            hideCloseButton
            title="The form could not be loaded"
            subtitle="Reload the page to try again."
          />
        ) : (
          <Form
            aria-label="Account request"
            onSubmit={(event) => {
              event.preventDefault();
              if (step === 0) next();
              else void send();
            }}
          >
            <Stack gap={6}>
              {step === 0 ? (
                <>
                  <div className="request-account__pair">
                    <TextInput
                      id="request-first-name"
                      labelText="First name"
                      autoComplete="given-name"
                      maxLength={100}
                      value={answers.firstName}
                      invalid={Boolean(problems.firstName)}
                      invalidText={problems.firstName}
                      onChange={(event) => set("firstName", event.target.value)}
                    />
                    <TextInput
                      id="request-last-name"
                      labelText="Last name"
                      autoComplete="family-name"
                      maxLength={100}
                      value={answers.lastName}
                      invalid={Boolean(problems.lastName)}
                      invalidText={problems.lastName}
                      onChange={(event) => set("lastName", event.target.value)}
                    />
                  </div>
                  <TextInput
                    id="request-email"
                    type="email"
                    labelText="Email"
                    helperText="Use your work email; the link to set your password is sent here."
                    autoComplete="email"
                    maxLength={254}
                    value={answers.email}
                    invalid={Boolean(problems.email)}
                    invalidText={problems.email}
                    onChange={(event) => set("email", event.target.value)}
                  />
                  <TextInput
                    id="request-phone"
                    type="tel"
                    labelText="Phone number"
                    placeholder="e.g. 0772 123456"
                    autoComplete="tel"
                    maxLength={30}
                    value={answers.phoneNumber}
                    invalid={Boolean(problems.phoneNumber)}
                    invalidText={problems.phoneNumber}
                    onChange={(event) => set("phoneNumber", event.target.value)}
                  />
                  <TextInput
                    id="request-job-title"
                    labelText="Job title"
                    autoComplete="organization-title"
                    maxLength={100}
                    value={answers.jobTitle}
                    invalid={Boolean(problems.jobTitle)}
                    invalidText={problems.jobTitle}
                    onChange={(event) => set("jobTitle", event.target.value)}
                  />
                  <ComboBox<string>
                    id="request-district"
                    titleText="District"
                    placeholder="Type to find your district"
                    items={choices.districts}
                    selectedItem={answers.district || null}
                    itemToString={(item) => item ?? ""}
                    invalid={Boolean(problems.district)}
                    invalidText={problems.district}
                    onChange={({ selectedItem }) => set("district", selectedItem ?? "")}
                  />
                  <Dropdown<string>
                    id="request-organisation-category"
                    titleText="Organization category"
                    label="Choose"
                    items={choices.organisationCategories}
                    selectedItem={answers.organisationCategory || undefined}
                    invalid={Boolean(problems.organisationCategory)}
                    invalidText={problems.organisationCategory}
                    onChange={({ selectedItem }) => {
                      set("organisationCategory", selectedItem ?? "");
                      set("organisation", "");
                      setPartnerChoice(null);
                    }}
                  />
                </>
              ) : (
                <>
                  {isPartner && (
                    <ComboBox<string>
                      id="request-partner"
                      titleText="Organization"
                      placeholder="Type to find your organization"
                      items={[...choices.partners, PARTNER_NOT_LISTED]}
                      selectedItem={partnerChoice}
                      itemToString={(item) => item ?? ""}
                      invalid={Boolean(problems.organisation) && !typingOrganisation}
                      invalidText={problems.organisation}
                      onChange={({ selectedItem }) => {
                        setPartnerChoice(selectedItem ?? null);
                        set(
                          "organisation",
                          selectedItem && selectedItem !== PARTNER_NOT_LISTED ? selectedItem : "",
                        );
                      }}
                    />
                  )}
                  {typingOrganisation && (
                    <TextInput
                      id="request-organisation"
                      labelText={isPartner ? "Organization name" : "Organization or department"}
                      placeholder={
                        isPartner ? "" : "e.g. Masaka DHO, MoH Division of Health Information"
                      }
                      autoComplete="organization"
                      maxLength={100}
                      value={answers.organisation}
                      invalid={Boolean(problems.organisation)}
                      invalidText={problems.organisation}
                      onChange={(event) => set("organisation", event.target.value)}
                    />
                  )}
                  <fieldset className="request-account__apps">
                    <legend className="cds--label">Applications you need</legend>
                    <p className="request-account__hint">
                      Reports, documents and the issue tracker come with every account.
                    </p>
                    {choices.applications.map((app) => (
                      <Checkbox
                        key={app.clientId}
                        id={`request-app-${app.clientId}`}
                        labelText={app.displayName}
                        checked={answers.applications.includes(app.clientId)}
                        onChange={(_, { checked }) =>
                          set(
                            "applications",
                            checked
                              ? [...answers.applications, app.clientId]
                              : answers.applications.filter((id) => id !== app.clientId),
                          )
                        }
                      />
                    ))}
                    {problems.applications && (
                      <p className="request-account__error" role="alert">
                        {problems.applications}
                      </p>
                    )}
                  </fieldset>
                </>
              )}

              <div className="request-account__trap" aria-hidden="true">
                <label htmlFor="request-website">Website</label>
                <input
                  id="request-website"
                  tabIndex={-1}
                  autoComplete="off"
                  value={website}
                  onChange={(event) => setWebsite(event.target.value)}
                />
              </div>

              {failure && (
                <InlineNotification
                  kind="error"
                  lowContrast
                  title="Not sent"
                  subtitle={failure}
                  onClose={() => setFailure(null)}
                />
              )}

              <div className="request-account__actions">
                {step === 1 && (
                  <Button
                    kind="secondary"
                    renderIcon={ArrowLeft}
                    onClick={() => setStep(0)}
                    disabled={sending}
                  >
                    Back
                  </Button>
                )}
                {step === 0 ? (
                  <Button type="submit" renderIcon={ArrowRight}>
                    Next
                  </Button>
                ) : (
                  <Button type="submit" renderIcon={Send} disabled={sending}>
                    {sending ? "Sending…" : "Send request"}
                  </Button>
                )}
              </div>
            </Stack>
          </Form>
        )}
        <p className="request-account__footer">
          Already have an account? <Link to="/">Sign in from the portal home page</Link>. Never send
          a password in this form.
        </p>
      </Tile>
    </div>
  );
}
