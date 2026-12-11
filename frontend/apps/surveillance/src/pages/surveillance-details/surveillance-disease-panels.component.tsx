import { Button, InlineLoading } from "@carbon/react";
import { useMemo } from "react";
import { ExtensionSlot, useAppExtensionSlot } from "@moh-sso/framework";

/** Panels other modules add to a disease's page (docs/portal-extension-system.md). */
export const DISEASE_PANELS_SLOT = {
  name: "surveillance.disease.panels",
  owner: "@moh-sso/surveillance",
  description:
    "Panels about the disease on its details page, from other modules, with the page's disease, week and location in slotState.",
  maxInstances: 4,
};

type Props = {
  disease: { id: string; name: string; slug: string } | null;
  epiWeek: { id: string; year: number; week: number } | null;
  regionId: string;
  districtId: string;
  subCountyId: string;
};

/**
 * Panels that other modules contribute to the disease page
 * (`surveillance.disease.panels`), after the page's own resources. They follow the
 * page's selection through slotState and update in place when it changes.
 * Renders nothing when extension slots are off or none apply to the user.
 */
export function DiseasePanelExtensions({
  disease,
  epiWeek,
  regionId,
  districtId,
  subCountyId,
}: Props) {
  const slot = useAppExtensionSlot(DISEASE_PANELS_SLOT);
  const slotState = useMemo(
    () => ({
      disease,
      epiWeek,
      location: {
        regionId: regionId || null,
        districtId: districtId || null,
        subCountyId: subCountyId || null,
      },
    }),
    [disease, epiWeek, regionId, districtId, subCountyId],
  );

  if (!slot || !disease) return null;
  return (
    <ExtensionSlot
      name={DISEASE_PANELS_SLOT.name}
      label={`More about ${disease.name}`}
      access={slot.access}
      configuration={slot.configuration}
      services={slot.services}
      slotState={slotState}
      unstyled
      className="disease-details-page__extensions"
      itemClassName="disease-details-page__tile"
      renderLoading={(instance) => <InlineLoading description={`Loading ${instance.title}…`} />}
      renderError={({ instance, retry }) => (
        <div role="alert">
          <h2>{instance.title}</h2>
          <p>This panel could not be shown.</p>
          <Button kind="tertiary" size="sm" onClick={retry}>
            Try again
          </Button>
        </div>
      )}
    />
  );
}
