import test from 'node:test';
import assert from 'node:assert/strict';
import { emptyDraft, parseOnboardingDraft, exportOnboardingDraft } from '../apps/clients/src/components/onboarding-draft.ts';

test('promotion keeps source environment until the admin reviews the target', () => {
  const draft = { ...emptyDraft('development'), clientId: 'timesheets', name: 'Timesheets', owner: 'Workforce', supportEmail: 'support@example.invalid' };
  assert.deepEqual(parseOnboardingDraft(exportOnboardingDraft(draft)), draft);
  assert.equal(parseOnboardingDraft(exportOnboardingDraft(draft)).environment, 'development');
});
test('rejects credentials, full realm exports, prototype keys and malformed documents', () => {
  const draft = emptyDraft('staging');
  for (const value of [{ ...draft, secret: 'fixture' }, { ...draft, credentials: [] }, { ...draft, users: [] }, { ...draft, version: 2 }, { ...draft, redirectUris: [42] }, { ...draft, launcher: 'true' }, { ...draft, constructor: 'unexpected' }]) {
    assert.throws(() => parseOnboardingDraft(JSON.stringify(value)));
  }
});
test('accepts only a JSON object, so a realm export or list is refused', () => {
  for (const text of ['[]', 'null', '"draft"', '42', JSON.stringify({ realm: 'MoH', clients: [] })]) {
    assert.throws(() => parseOnboardingDraft(text));
  }
  assert.throws(() => parseOnboardingDraft('{not json'), SyntaxError);
});
test('every field must be present with the right type', () => {
  const draft = { ...emptyDraft('production'), clientId: 'clims', name: 'CLIMS' };
  for (const key of ['clientId', 'name', 'description', 'owner', 'supportEmail', 'profile', 'environment', 'rootUrl', 'redirectUris', 'logoutUris', 'webOrigins', 'launcher']) {
    const missing = { ...draft };
    delete missing[key];
    assert.throws(() => parseOnboardingDraft(JSON.stringify(missing)), new RegExp(key === 'launcher' ? 'launcher' : key));
    assert.throws(() => parseOnboardingDraft(JSON.stringify({ ...draft, [key]: {} })));
  }
});
test('the back-channel logout URL is optional, trimmed on export and dropped when blank', () => {
  const draft = { ...emptyDraft('production'), clientId: 'clims', name: 'CLIMS' };
  assert.equal('backchannelLogoutUrl' in JSON.parse(exportOnboardingDraft({ ...draft, backchannelLogoutUrl: '  ' })), false);
  assert.equal(JSON.parse(exportOnboardingDraft({ ...draft, backchannelLogoutUrl: ' https://clims.example.invalid/logout ' })).backchannelLogoutUrl, 'https://clims.example.invalid/logout');
  assert.equal(parseOnboardingDraft(JSON.stringify({ ...draft, backchannelLogoutUrl: 'https://clims.example.invalid/logout' })).backchannelLogoutUrl, 'https://clims.example.invalid/logout');
  assert.throws(() => parseOnboardingDraft(JSON.stringify({ ...draft, backchannelLogoutUrl: 5 })), /backchannelLogoutUrl/);
});
test('export refuses a draft carrying anything beyond the configuration', () => {
  const draft = { ...emptyDraft('production'), clientId: 'clims', name: 'CLIMS' };
  for (const extra of [{ secret: 'fixture' }, { clientSecret: 'fixture' }, { attributes: {} }]) {
    assert.throws(() => exportOnboardingDraft({ ...draft, ...extra }));
  }
});
