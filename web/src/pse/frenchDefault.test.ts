import { describe, expect, it } from "vitest";
import { householdLanguageFor, withConsoleLanguage } from "../pages/setup/language";
import { freshInstallLanguages, frenchOverDefaults } from "./frenchDefault";

const fresh = {
  setupComplete: false,
  remembered: null,
  browserLanguages: ["en-US"],
  catalogLanguage: "en-US",
  audioLanguages: [],
  subtitleLanguages: [],
  preferOriginal: false,
};

describe("first-install language", () => {
  it("proposes French, keeping a French region from the browser", () => {
    expect(freshInstallLanguages(fresh)).toEqual(["fr-FR"]);
    expect(freshInstallLanguages({ ...fresh, browserLanguages: ["fr-CA", "en"] })).toEqual([
      "fr-CA",
    ]);
    const choice = householdLanguageFor({ ...fresh, catalogRegion: "US" });
    expect(choice).toMatchObject({ console: "fr", metadata: "fr-FR", audio: "fr" });
  });
  it("respects a language already chosen or stored", () => {
    expect(freshInstallLanguages({ ...fresh, remembered: "en" })).toEqual(["en"]);
    expect(freshInstallLanguages({ ...fresh, setupComplete: true })).toBeNull();
    expect(freshInstallLanguages({ ...fresh, audioLanguages: ["en"] })).toBeNull();
    expect(freshInstallLanguages({ ...fresh, catalogLanguage: "de-DE" })).toBeNull();
  });
});

const everything = { console: "fr", metadata: "fr-FR", region: "FR", audio: "fr", subtitle: "fr" };
const english = { console: "fr", metadata: "en-US", region: "US", audio: "en", subtitle: "en" };

describe("French chosen", () => {
  it("preselects every field in French", () => {
    expect(frenchOverDefaults(english)).toEqual(everything);
    expect(withConsoleLanguage({ ...english, console: "en" }, "fr")).toEqual(everything);
    expect(
      householdLanguageFor({
        setupComplete: true,
        catalogLanguage: "en-US",
        catalogRegion: "US",
        audioLanguages: ["en"],
        subtitleLanguages: ["en"],
        preferOriginal: false,
        browserLanguages: ["fr-FR"],
      }),
    ).toEqual(everything);
  });
  it("keeps a choice that differs from the English defaults", () => {
    const own = { ...english, audio: "ja" };
    expect(frenchOverDefaults(own)).toEqual(own);
    expect(frenchOverDefaults({ ...english, console: "en" }).metadata).toBe("en-US");
  });
});
