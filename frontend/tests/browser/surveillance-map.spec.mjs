import { test, expect } from "@playwright/test";
import { URL } from "node:url";
import { readFileSync } from "node:fs";
import { districtKey } from "../../apps/surveillance/src/pages/surveillance-geography.ts";
import {
  buildMapMetrics,
  subcountyMetricKey,
} from "../../apps/surveillance/src/pages/surveillance-map-metrics.ts";

const base = "/apps/dwh/surveillance";

// Searchable dropdowns: type into one by its label, then pick an option by its text.
async function choose(page, label, option) {
  await page.getByRole("combobox", { name: label, exact: true }).fill(option);
  await page.getByRole("option", { name: option, exact: true }).click();
}
const weekId = "00000000-0000-0000-0000-000000000053";
const diseases = [
  { id: "measles", name: "Measles" },
  { id: "malaria", name: "Malaria" },
  { id: "paralysis", name: "Acute Flaccid Paralysis" },
];
const user = {
  id: "00000000-0000-0000-0000-000000000001",
  username: "navigation-reviewer",
  enabled: true,
  emailVerified: true,
  requirePwdChange: false,
  isAdmin: true,
  isUser: true,
  realmRoles: ["admin"],
  clientRoles: {},
  permissions: [
    "portal:access",
    "systems:read",
    "systems:launch",
    "surveillance:read",
    "documents:read",
    "document_templates:read",
  ],
  systems: ["data-statistics"],
  accessibleSystems: [],
};

function polygon(district, subcounty, x) {
  return {
    type: "Feature",
    properties: { District: district, Subcounty: subcounty },
    geometry: {
      type: "Polygon",
      coordinates: [
        [
          [x, 1],
          [x + 0.1, 1],
          [x + 0.1, 1.1],
          [x, 1.1],
          [x, 1],
        ],
      ],
    },
  };
}
const hoimaCityBoundary = JSON.parse(
  readFileSync(
    new URL("../../../backend/modules/geojson/maps/uganda_districts.geojson", import.meta.url),
    "utf8",
  ),
).features.find((feature) => feature.properties.District === "HOIMA CITY");
const citySubcounties = JSON.parse(
  readFileSync(
    new URL("../../../backend/modules/geojson/maps/uganda_subcounties.geojson", import.meta.url),
    "utf8",
  ),
).features.filter((feature) => feature.properties.District === "HOIMA CITY");
const collection = (features) => ({ type: "FeatureCollection", features });
const emptySummary = { districts: [], sub_counties: [], top_facilities: [] };
// The dashboard offers only weeks that have ended, so fixture weeks end in the past.
const endedWeek = (id, epi_week, epi_year = 2026, has_reports = true) => ({
  id,
  epi_year,
  epi_week,
  has_reports,
  week_start_date: "2026-01-01",
  week_end_date: "2026-01-07",
});

async function mapFixture(
  page,
  noBoundaries = false,
  includeCity = false,
  statuses = ["MAROON", "RED"],
  metrics = emptySummary,
  weeks = [endedWeek(weekId, 39)],
  cityReportingSubcounties = [{ id: "council", name: "Hoima City Council" }],
) {
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/ssobackend/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    let data = [];
    if (path.endsWith("/auth/me")) data = { user };
    else if (path.endsWith("/notifications/count/unread")) data = { count: 0 };
    else if (path.endsWith("/surveillance/weeks")) data = weeks;
    else if (path.includes("/facility-weekly-metrics/week/")) {
      if (metrics === "unavailable")
        return route.fulfill({ status: 503, json: { success: false } });
      // The dashboard reads the week's summary; disease pages read the facility rows.
      if (!path.endsWith("/summary")) data = [];
      else data = typeof metrics === "function" ? await metrics(path.split("/").at(-2)) : metrics;
    } else if (path.endsWith("/surveillance/diseases")) data = diseases;
    else if (path.endsWith("/surveillance/regions")) data = [{ id: "bunyoro", name: "Bunyoro" }];
    else if (path.endsWith("/surveillance/districts"))
      data = [
        { id: "city", name: "Hoima City", region_id: "bunyoro" },
        { id: "alpha", name: "Alpha", region_id: "bunyoro" },
      ];
    else if (path.endsWith("/regions/bunyoro/districts"))
      data = [
        { id: "city", name: "Hoima City" },
        { id: "alpha", name: "Alpha" },
      ];
    else if (path.endsWith("/districts/city/subcounties")) data = cityReportingSubcounties;
    else if (path.endsWith("/districts/alpha/subcounties")) data = [{ id: "twin", name: "Twin" }];
    else if (path.endsWith("/geo_districts"))
      data = collection(noBoundaries ? [] : [hoimaCityBoundary, polygon("Alpha", "", 32)]);
    else if (path.endsWith("/geo_subcounties"))
      data = collection(
        noBoundaries
          ? []
          : [
              polygon("Alpha", "Twin", 32),
              polygon("Other district", "Twin", 33),
              ...(includeCity ? citySubcounties : []),
            ],
      );
    else if (path.includes("/geojson/")) data = collection([]);
    else if (path.includes("/weekly-statuses/"))
      data = statuses.map((status, i) => ({
        id: String(i),
        epi_week_id: weekId,
        region_id: "bunyoro",
        region_name: "Bunyoro",
        district_id: "city",
        district_name: "Hoima City",
        disease_id: diseases[i].id,
        status,
      }));
    await route.fulfill({ json: { success: true, data } });
  });
  return errors;
}

for (const width of [390, 1440]) {
  test(`map retains district fallback and correct boundaries at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 1000 });
    const errors = await mapFixture(page);
    await page.goto(base);
    for (const [tone, colour] of [
      ["immediate-action", "rgb(125, 23, 51)"],
      ["take-action", "rgb(230, 139, 125)"],
      ["alert", "rgb(228, 214, 78)"],
      ["watch", "rgb(167, 226, 182)"],
    ]) {
      await expect(page.locator(`.surveillance-tile--${tone}`)).toHaveCSS(
        "background-color",
        colour,
      );
    }
    await choose(page, "Region", "Bunyoro");
    // Typing narrows the districts to the matching ones (once the region's list has loaded).

    await expect(async () => {
      await page.getByRole("combobox", { name: "District", exact: true }).fill("hoima");

      await expect(page.getByRole("option")).toHaveCount(1, { timeout: 1000 });
    }).toPass();
    await expect(page.getByRole("option", { name: "Hoima City", exact: true })).toHaveCount(1);
    await page.getByRole("option", { name: "Hoima City", exact: true }).click();
    await expect(
      page.getByText("Sub-county boundaries are unavailable", { exact: false }),
    ).toBeVisible();
    const paths = page.locator(".surveillance-map__leaflet path.leaflet-interactive");
    await expect(paths).toHaveCount(1);
    await expect(paths.first()).toHaveCSS("fill", "rgb(125, 23, 51)");
    await paths.first().hover();
    await expect(page.locator(".leaflet-tooltip")).toContainText("HOIMA CITY");
    await expect(page.locator(".leaflet-tooltip")).toContainText("MAROON");
    await expect(page.locator(".leaflet-tooltip")).toContainText("Reported cases: No data");
    await expect(page.locator(".leaflet-tooltip")).toContainText("Reporting facilities: No data");
    await expect(
      page.getByText("No facility reports for the selected week and location.", { exact: true }),
    ).toBeVisible();
    await page.screenshot({ path: `/tmp/moh-map-fallback-${width}.png`, fullPage: true });
    await choose(page, "District", "Alpha");
    await expect(
      page.getByText("Sub-county boundaries are unavailable", { exact: false }),
    ).toHaveCount(0);
    await expect(paths).toHaveCount(1);
    await expect(page.locator(".leaflet-tooltip").filter({ hasText: "HOIMA CITY" })).toHaveCount(0);
    await paths.first().hover();
    await expect(page.locator(".leaflet-tooltip")).toContainText("Twin");
    await expect(paths.first()).toHaveCSS("fill", "rgb(199, 220, 237)");
    expect(errors).toEqual([]);
  });
}

test("map totals keep the backend's figures and same-named sub-counties separate", () => {
  const area = (district_name, sub_county_name, cases, facilities) => ({
    district_id: district_name,
    district_name,
    sub_county_id: sub_county_name,
    sub_county_name,
    cases,
    facilities,
  });
  const totals = buildMapMetrics({
    districts: [{ district_id: "alpha", district_name: "Alpha", cases: 25, facilities: 2 }],
    sub_counties: [
      area("Alpha", "Twin", 25, 2),
      area("Other district", "Twin", 400, 1),
      area("Alpha", " ", 9, 1),
    ],
    top_facilities: [],
  });
  expect(totals.districts.get("alpha")).toEqual({ cases: 25, facilities: 2 });
  expect(totals.subcounties.get(subcountyMetricKey("Alpha", "Twin"))).toEqual({
    cases: 25,
    facilities: 2,
  });
  expect(totals.subcounties.get(subcountyMetricKey("Other district", "Twin")).cases).toBe(400);
  expect(totals.subcounties.size).toBe(2);
  expect(buildMapMetrics(undefined).districts.size).toBe(0);
});

for (const width of [390, 1440]) {
  test(`map tooltip shows cases and distinct reporting facilities and refreshes by week at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 1000 });
    const nextWeek = "00000000-0000-0000-0000-000000000054";
    const city = (cases, facilities) => ({
      districts: [{ district_id: "city", district_name: "Hoima City", cases, facilities }],
      sub_counties: [],
      top_facilities: [],
    });
    let release;
    const nextMetrics = new Promise((resolve) => {
      release = resolve;
    });
    await mapFixture(
      page,
      false,
      false,
      ["MAROON", "RED"],
      async (week) => (week === nextWeek ? nextMetrics : city(25, 2)),
      // Newest first: week 39 opens, and week 38 is picked next.
      [endedWeek(weekId, 39), endedWeek(nextWeek, 38)],
    );
    await page.goto(base);
    await choose(page, "Region", "Bunyoro");
    await choose(page, "District", "Hoima City");
    const area = page.locator(".surveillance-map__leaflet path.leaflet-interactive").first();
    await area.hover();
    await expect(page.locator(".leaflet-tooltip")).toContainText("Reported cases: 25");
    await expect(page.locator(".leaflet-tooltip")).toContainText("Reporting facilities: 2");
    await choose(page, "EPI Week", "2026 - Week 38");
    await area.hover();
    await expect(page.locator(".leaflet-tooltip")).toHaveCount(1);
    await expect(page.locator(".leaflet-tooltip")).toContainText("Reported cases: Loading…");
    release(city(0, 1));
    await expect(page.getByText("Week 38 2026", { exact: true })).toBeVisible();
    await area.hover();
    await expect(page.locator(".leaflet-tooltip")).toHaveCount(1);
    await expect(page.locator(".leaflet-tooltip")).toContainText("Reported cases: 0");
    await expect(page.locator(".leaflet-tooltip")).toContainText("Reporting facilities: 1");
  });
}

test("map tooltip does not report zero cases when the metrics request fails", async ({ page }) => {
  await mapFixture(page, false, false, ["MAROON"], "unavailable");
  await page.goto(base);
  const area = page.locator(".surveillance-map__leaflet path.leaflet-interactive").first();
  await area.hover();
  await expect(page.locator(".leaflet-tooltip")).toContainText("Reported cases: Unavailable");
  await expect(page.locator(".leaflet-tooltip")).toContainText("Reporting facilities: Unavailable");
});

test("missing boundaries show an explanation instead of a blank map", async ({ page }) => {
  await mapFixture(page, true);
  await page.goto(base);
  await expect(
    page.getByText("No map boundaries are available for the selected location."),
  ).toBeVisible();
  await expect(page.locator(".surveillance-map__canvas")).toBeHidden();
});

test("a district whose reporting sub-counties match no boundary shows its own status", async ({
  page,
}) => {
  // Hoima City reports under "Hoima City Council", a local government, while its
  // boundaries are the UBOS divisions: no division can be coloured.
  const errors = await mapFixture(page, false, true);
  await page.goto(base);
  await choose(page, "Region", "Bunyoro");
  await choose(page, "District", "Hoima City");
  await expect(
    page.getByText("Sub-county flags are not available for this district yet", { exact: false }),
  ).toBeVisible();
  const paths = page.locator(".surveillance-map__leaflet path.leaflet-interactive");
  await expect(paths).toHaveCount(1);
  await expect(paths.first()).toHaveCSS("fill", "rgb(125, 23, 51)");
  await paths.first().hover();
  await expect(page.locator(".leaflet-tooltip")).toContainText("HOIMA CITY");
  await expect(page.locator(".leaflet-tooltip")).toContainText("MAROON");
  await page.screenshot({ path: "/tmp/moh-unmapped-district.png", fullPage: true });
  expect(errors).toEqual([]);
});

test("UBOS city divisions render without assigning district flags to sub-counties", async ({
  page,
}) => {
  const errors = await mapFixture(page, false, true, ["MAROON", "RED"], emptySummary, undefined, [
    { id: "council", name: "Hoima City Council" },
    { id: "east", name: "Hoima East Division" },
  ]);
  await page.goto(base);
  await choose(page, "Region", "Bunyoro");
  // Typing narrows the districts to the matching ones (once the region's list has loaded).

  await expect(async () => {
    await page.getByRole("combobox", { name: "District", exact: true }).fill("hoima");

    await expect(page.getByRole("option")).toHaveCount(1, { timeout: 1000 });
  }).toPass();
  await expect(page.getByRole("option", { name: "Hoima City", exact: true })).toHaveCount(1);
  await page.getByRole("option", { name: "Hoima City", exact: true }).click();
  await expect(
    page.getByText("Some geographic sub-counties are not yet linked", { exact: false }),
  ).toBeVisible();
  const paths = page.locator(".surveillance-map__leaflet path.leaflet-interactive");
  await expect(paths).toHaveCount(2);
  for (const path of await paths.all()) await expect(path).toHaveCSS("fill", "rgb(199, 220, 237)");
  await expect(page.getByRole("link", { name: "UBOS NPHC 2024 data" })).toBeVisible();
  await page.screenshot({ path: "/tmp/moh-ubos-city-divisions.png", fullPage: true });
  expect(citySubcounties.map((feature) => feature.properties.Subcounty).sort()).toEqual([
    "HOIMA EAST DIVISION",
    "HOIMA WEST DIVISION",
  ]);
  expect(errors).toEqual([]);
});

test("any district can be searched without a region, and choosing it selects its region", async ({
  page,
}) => {
  const errors = await mapFixture(page);
  await page.goto(base);
  await choose(page, "District", "Alpha");
  await expect(page.getByRole("combobox", { name: "Region", exact: true })).toHaveValue("Bunyoro");
  await expect(page.getByRole("combobox", { name: "District", exact: true })).toHaveValue("Alpha");
  const paths = page.locator(".surveillance-map__leaflet path.leaflet-interactive");
  await paths.first().hover();
  await expect(page.locator(".leaflet-tooltip")).toContainText("Twin");
  expect(errors).toEqual([]);
});

test("the dashboard opens on the newest finished week that has reports", async ({ page }) => {
  const reportedWeek = "00000000-0000-0000-0000-000000000052";
  await mapFixture(page, false, false, ["MAROON"], emptySummary, [
    endedWeek(weekId, 40, 2026, false),
    endedWeek(reportedWeek, 39),
  ]);
  await page.goto(base);
  const weekBox = page.getByRole("combobox", { name: "EPI Week", exact: true });
  await expect(weekBox).toHaveValue("2026 - Week 39");
  // A finished week without reports is not offered.
  await weekBox.fill("2026");
  await expect(page.getByRole("option", { name: "2026 - Week 39", exact: true })).toBeVisible();
  await expect(page.getByRole("option", { name: "2026 - Week 40", exact: true })).toHaveCount(0);
});

test("the page header describes the monitored priority diseases", async ({ page }) => {
  await mapFixture(page);
  await page.goto(base);
  await expect(page.locator(".moh-page-shell__subtitle")).toContainText(
    "surveillance suspected cases for Uganda's priority diseases",
  );
  await expect(page.locator(".moh-page-shell__subtitle")).toContainText(
    "Perinatal deaths and Mpox.",
  );
});

for (const [status, tone, colour] of [
  ["MAROON", "immediate-action", "rgb(125, 23, 51)"],
  ["RED", "take-action", "rgb(230, 139, 125)"],
  ["YELLOW", "alert", "rgb(228, 214, 78)"],
  ["GREEN", "watch", "rgb(167, 226, 182)"],
]) {
  test(`${status} tile, map fill and legend share an exact colour`, async ({ page }) => {
    await mapFixture(page, false, false, [status]);
    await page.goto(base);
    await expect(page.locator(`.surveillance-tile--${tone}`)).toHaveCSS("background-color", colour);
    await expect(
      page.locator(`.surveillance-map__legend-swatch--${status.toLowerCase()}`),
    ).toHaveCSS("background-color", colour);
    await expect(
      page.locator(".surveillance-map__leaflet path.leaflet-interactive").first(),
    ).toHaveCSS("fill", colour);
  });
}

test("bundled sub-county boundaries cover every existing district name", () => {
  const readLayer = (name) =>
    JSON.parse(
      readFileSync(
        new URL(`../../../backend/modules/geojson/maps/${name}.geojson`, import.meta.url),
        "utf8",
      ),
    ).features;
  const names = (features) =>
    [...new Set(features.map((feature) => districtKey(feature.properties.District)))].sort();
  expect(names(readLayer("uganda_subcounties"))).toEqual(names(readLayer("uganda_districts")));
});

for (const route of [base, `${base}/measles`]) {
  test(`surveillance recovers automatically from an Observatory outage on ${route}`, async ({
    page,
  }) => {
    const errors = await mapFixture(page);
    let available = false;
    await page.route("**/ssobackend/**/surveillance/**", async (request) => {
      if (available) return request.fallback();
      return request.fulfill({
        status: 503,
        json: {
          success: false,
          error: { code: "OBSERVATORY_UNAVAILABLE", message: "Temporarily unavailable" },
        },
      });
    });
    await page.clock.install();
    await page.goto(route);
    await expect(
      page.getByText("Surveillance temporarily unavailable", { exact: true }),
    ).toBeVisible();
    available = true;
    await page.clock.fastForward(16_000);
    await expect(
      page.getByText("Surveillance temporarily unavailable", { exact: true }),
    ).toBeHidden();
    await expect(
      page.getByRole("heading", {
        name: route === base ? "Surveillance Dashboard" : "Measles",
        exact: true,
      }),
    ).toBeVisible();
    expect(errors).toEqual([]);
  });
}
