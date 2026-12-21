import test from "node:test";
import assert from "node:assert/strict";
import {
  aboutYouProblems,
  EMPTY_ANSWERS,
  hasProblems,
  organisationProblems,
  PARTNER_NOT_LISTED,
  submission,
} from "../apps/shell/src/app/request-account/request-account-model.ts";
import {
  applicationNames,
  approvalMessage,
  initialApplications,
  offeredSystems,
  usernameProblem,
} from "../apps/users/src/components/account-request-review.ts";

const choices = {
  districts: ["Gulu City", "Gulu District"],
  organisationCategories: ["Ministry of Health (MoH)", "Implementing Partner"],
  partners: ["Baylor Uganda"],
  applications: [
    { clientId: "clims", displayName: "CLIMS" },
    { clientId: "poesgo", displayName: "POES" },
  ],
};

const filled = {
  ...EMPTY_ANSWERS,
  firstName: " Grace ",
  lastName: "Akello",
  email: "grace@example.org ",
  phoneNumber: "0772 123456",
  jobTitle: "Data officer",
  district: "Gulu City",
  organisationCategory: "Ministry of Health (MoH)",
  organisation: "MoH",
  applications: ["clims"],
};

test("request form: the first page needs every answer from the access form", () => {
  const empty = aboutYouProblems(EMPTY_ANSWERS, choices);
  assert.deepEqual(Object.keys(empty).sort(), [
    "district",
    "email",
    "firstName",
    "jobTitle",
    "lastName",
    "organisationCategory",
    "phoneNumber",
  ]);
  assert.equal(hasProblems(aboutYouProblems(filled, choices)), false);
});

test("request form: email, phone and listed choices are checked", () => {
  const bad = aboutYouProblems(
    { ...filled, email: "grace@", phoneNumber: "12345", district: "Atlantis" },
    choices,
  );
  assert.ok(bad.email && bad.phoneNumber && bad.district);
  assert.equal(
    aboutYouProblems({ ...filled, phoneNumber: "+256 772-123-456" }, choices).phoneNumber,
    undefined,
  );
  assert.match(aboutYouProblems({ ...filled, phoneNumber: "07x2" }, choices).phoneNumber, /digits/);
});

test("request form: the second page needs an organisation and an application", () => {
  assert.deepEqual(
    Object.keys(organisationProblems({ ...filled, organisation: "", applications: [] })).sort(),
    ["applications", "organisation"],
  );
  // Choosing "not listed" without typing a name is not an organisation.
  assert.ok(organisationProblems({ ...filled, organisation: PARTNER_NOT_LISTED }).organisation);
  assert.equal(hasProblems(organisationProblems(filled)), false);
});

test("request form: answers are sent trimmed", () => {
  const sent = submission(filled);
  assert.equal(sent.firstName, "Grace");
  assert.equal(sent.email, "grace@example.org");
});

const systems = [
  {
    clientId: "clims",
    displayName: "CLIMS",
    accessRoles: ["clims_access"],
    roles: [
      { name: "clims_lab", enabled: true },
      { name: "clims_access", enabled: true },
    ],
  },
  { clientId: "poesgo", accessRoles: [], roles: [{ name: "poes_user", enabled: true }] },
  { clientId: "off", accessRoles: ["off_access"], roles: [{ name: "off_access", enabled: false }] },
  { clientId: "admin-console", accessRoles: ["admin"], roles: [{ name: "admin", enabled: true }] },
];

test("review: each application asked for starts with the role that opens it", () => {
  assert.deepEqual(initialApplications(["clims", "poesgo", "off", "gone"], systems), {
    clims: ["clims_access"],
    poesgo: ["poes_user"],
  });
});

test("review: only applications offered on the form can be given", () => {
  assert.deepEqual(
    offeredSystems(systems, choices.applications).map((s) => s.clientId),
    ["clims", "poesgo"],
  );
  assert.deepEqual(applicationNames(["poesgo", "old"], choices.applications), ["POES", "old"]);
});

test("review: usernames follow Keycloak's rule", () => {
  assert.equal(usernameProblem("grace.akello"), null);
  assert.ok(usernameProblem(""));
  assert.ok(usernameProblem("Grace"));
  assert.ok(usernameProblem(".grace"));
});

test("review: the approval message says what is left undone", () => {
  assert.equal(approvalMessage({ username: "grace", onboardingEmail: "sent" }).kind, "success");
  const partial = approvalMessage({
    username: "grace",
    onboardingEmail: "failed",
    unfinished: ["the email could not be sent"],
  });
  assert.equal(partial.kind, "warning");
  assert.match(partial.subtitle, /the email could not be sent/);
});
