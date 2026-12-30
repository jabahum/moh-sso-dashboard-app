// Plain helpers for the account request form, kept free of React so node
// --test can cover them. The server checks the same rules.

export interface AccountRequestChoices {
  districts: string[];
  organisationCategories: string[];
  partners: string[];
  applications: { clientId: string; displayName: string }[];
}

export interface AccountRequestAnswers {
  firstName: string;
  lastName: string;
  email: string;
  phoneNumber: string;
  jobTitle: string;
  district: string;
  organisationCategory: string;
  organisation: string;
  applications: string[];
}

export const IMPLEMENTING_PARTNER = "Implementing Partner";
/** The partner list's last choice: type the organisation instead. */
export const PARTNER_NOT_LISTED = "My organisation is not listed";

export const EMPTY_ANSWERS: AccountRequestAnswers = {
  firstName: "",
  lastName: "",
  email: "",
  phoneNumber: "",
  jobTitle: "",
  district: "",
  organisationCategory: "",
  organisation: "",
  applications: [],
};

export type Problems = Partial<Record<keyof AccountRequestAnswers, string>>;

const LIMITS: Partial<Record<keyof AccountRequestAnswers, number>> = {
  firstName: 100,
  lastName: 100,
  email: 254,
  // The account's profile allows 100, so approval takes the answers as sent.
  jobTitle: 100,
  organisation: 100,
};

/** The country code the server adds to a number written without one. */
const COUNTRY_CODE = "256";

export function phoneProblem(value: string): string | undefined {
  const phone = value.trim();
  if (!phone) return "Enter your phone number.";
  if (!/^\+?[\d\s().-]+$/.test(phone)) return "Use digits only, with an optional + at the start.";
  // Counted as the server writes it: +256 and the number, without its leading 0.
  const digits = phone.replace(/\D/g, "");
  let international: number;
  if (
    phone.startsWith("+") ||
    (digits.startsWith(COUNTRY_CODE) && digits.length >= COUNTRY_CODE.length + 9)
  )
    international = digits.length;
  else if (digits.startsWith("00")) international = digits.length - 2;
  else {
    // Written without the country code: a full subscriber number is needed.
    const national = digits.startsWith("0") ? digits.length - 1 : digits.length;
    if (national < 9) return "Enter a phone number such as 0772 123456 or +256 772 123456.";
    international = COUNTRY_CODE.length + national;
  }
  if (international < 8 || international > 15)
    return "Enter a phone number such as 0772 123456 or +256 772 123456.";
  return undefined;
}

export function emailProblem(value: string): string | undefined {
  const email = value.trim();
  if (!email) return "Enter your email address.";
  if (!/^[^\s@<>()]+@[^\s@<>()]+\.[^\s@<>()]+$/.test(email)) return "Enter a valid email address.";
  return undefined;
}

/** Problems with the first page's answers: who they are and where they work. */
export function aboutYouProblems(
  answers: AccountRequestAnswers,
  choices?: AccountRequestChoices,
): Problems {
  const problems: Problems = {};
  const required: [keyof AccountRequestAnswers, string][] = [
    ["firstName", "Enter your first name."],
    ["lastName", "Enter your last name."],
    ["jobTitle", "Enter your job title."],
  ];
  for (const [field, message] of required) {
    const value = String(answers[field]).trim();
    if (!value) problems[field] = message;
    else if (LIMITS[field] && value.length > (LIMITS[field] ?? 0))
      problems[field] = `Keep it to ${LIMITS[field]} characters.`;
  }
  const email = emailProblem(answers.email);
  if (email) problems.email = email;
  const phone = phoneProblem(answers.phoneNumber);
  if (phone) problems.phoneNumber = phone;
  if (!answers.district || (choices && !choices.districts.includes(answers.district)))
    problems.district = "Choose your district.";
  if (
    !answers.organisationCategory ||
    (choices && !choices.organisationCategories.includes(answers.organisationCategory))
  )
    problems.organisationCategory = "Choose your organisation category.";
  return problems;
}

/** Problems with the second page's answers: organisation and applications. */
export function organisationProblems(answers: AccountRequestAnswers): Problems {
  const problems: Problems = {};
  const organisation = answers.organisation.trim();
  if (!organisation || organisation === PARTNER_NOT_LISTED)
    problems.organisation = "Enter your organisation.";
  else if (organisation.length > 200) problems.organisation = "Keep it to 200 characters.";
  if (answers.applications.length === 0) problems.applications = "Choose at least one application.";
  return problems;
}

export const hasProblems = (problems: Problems) => Object.keys(problems).length > 0;

/** The answers as the server takes them, trimmed. */
export function submission(answers: AccountRequestAnswers): AccountRequestAnswers {
  return {
    ...answers,
    firstName: answers.firstName.trim(),
    lastName: answers.lastName.trim(),
    email: answers.email.trim(),
    phoneNumber: answers.phoneNumber.trim(),
    jobTitle: answers.jobTitle.trim(),
    organisation: answers.organisation.trim(),
  };
}
