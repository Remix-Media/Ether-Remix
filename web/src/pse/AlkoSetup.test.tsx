import { describe, expect, it } from "vitest";
import type { DebridProvider, EtherConfig } from "../lib/types";
import { alkoDefaults, alkoFrench, alkoOnly, alkoReady, type AlkoDraft } from "./AlkoSetup";

const account: DebridProvider = {
  id: "a",
  name: "",
  kind: "alldebrid",
  apiKey: "k",
  priority: 0,
  enabled: true,
};
const draft: AlkoDraft = { url: "http://stream-fusion:8080", key: "r", keySet: false };
const ok = { status: "ok" as const, durationMs: 1 };
const test = {
  signature: JSON.stringify(["k", null, draft.url, draft.key]),
  debrid: ok,
  sfr: ok,
};

describe("Alkodiques setup", () => {
  it("requires both tests on the values currently typed", () => {
    expect(alkoReady(account, draft, test)).toBe(true);
    expect(alkoReady(account, draft, undefined)).toBe(false);
    expect(alkoReady(account, { ...draft, key: "other" }, test)).toBe(false);
    expect(alkoReady({ ...account, apiKey: "other" }, draft, test)).toBe(false);
    expect(alkoReady(account, draft, { ...test, sfr: { status: "fail", message: "x" } })).toBe(
      false,
    );
  });
  it("keeps only the AllDebrid account enabled without removing anything", () => {
    const cfg = {
      usenet: { providers: [{ id: "u", enabled: true }] },
      indexers: [{ id: "i", enabled: true }],
      debrid: { providers: [account, { ...account, id: "b", kind: "realdebrid" }] },
    } as unknown as EtherConfig;
    const out = alkoOnly(cfg, "a");
    expect(out.usenet.providers).toEqual([{ id: "u", enabled: false }]);
    expect(out.indexers).toEqual([{ id: "i", enabled: false }]);
    expect(out.debrid?.providers?.map((p) => p.enabled)).toEqual([true, false]);
  });
  it("limits movies and shows to Alkodiques, with the French filter only in French", () => {
    expect(alkoDefaults(true)).toMatchObject({
      PSE_ALKO_ONLY_MOVIES: "on",
      PSE_ALKO_ONLY_SHOWS: "on",
      PSE_ALKO_LANG_FR: "on",
      PSE_INDEXER: "off",
    });
    expect(alkoDefaults(false).PSE_ALKO_LANG_FR).toBe("off");
    // Console en français alors que les fiches sont restées en anglais.
    expect(alkoFrench("fr", "en-US", "en")).toBe(true);
    expect(alkoFrench("en", "en-US", undefined)).toBe(false);
  });
});
