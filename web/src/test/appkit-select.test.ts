import { readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import ts from "typescript-api";
import { expect, it } from "vitest";

it("uses AppKit Select for console dropdowns", () => {
  const src = resolve("src");
  // Native controls shipped by Remix before the AppKit rule. Keep the
  // per-file ceiling explicit so a new dropdown cannot slip in elsewhere.
  const legacy: Record<string, number> = {
    "pages/collections/RSSCatalogues.tsx": 2,
    "pages/collections/RSSProxyFields.tsx": 1,
    "pse/AudiobookMetadata.tsx": 1,
    "pse/AudiobookTTS.tsx": 3,
    "pse/BookAcquisition.tsx": 1,
    "pse/CatalogHistory.tsx": 4,
    "pse/DiscoveryArtworkPacks.tsx": 2,
    "pse/DiscoveryCardStyles.tsx": 1,
    "pse/DiscoveryCardsPicker.tsx": 2,
    "pse/EbookRequest.tsx": 1,
    "pse/IndexerActivity.tsx": 1,
    "pse/LayoutTemplates.tsx": 4,
    "pse/LocalMediaHealth.tsx": 2,
    "pse/MusicDigarr.tsx": 1,
    "pse/MusicExplorer.tsx": 3,
    "pse/MusicFlows.tsx": 3,
    "pse/OwnedMedia.tsx": 1,
    "pse/PlaylistBrowser.tsx": 1,
    "pse/QuickSources.tsx": 1,
    "pse/ReleaseBrowser.tsx": 4,
    "pse/ReleaseLibrary.tsx": 3,
    "pse/RemixWizard.tsx": 1,
    "pse/Submaker.tsx": 3,
    "pse/audiobook/AudiobookReader.tsx": 4,
  };
  const violations: string[] = [];
  for (const file of readdirSync(src, { recursive: true, encoding: "utf8" })) {
    if (!file.endsWith(".tsx")) continue;
    const source = ts.createSourceFile(
      file,
      readFileSync(join(src, file), "utf8"),
      ts.ScriptTarget.Latest,
      false,
      ts.ScriptKind.TSX,
    );
    let remaining = legacy[file.replaceAll("\\", "/")] ?? 0;
    function visit(node: ts.Node) {
      if (
        (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) &&
        node.tagName.getText(source) === "select"
      ) {
        const { line } = source.getLineAndCharacterOfPosition(node.getStart(source));
        if (remaining-- <= 0) violations.push(`${file}:${line + 1}`);
      }
      ts.forEachChild(node, visit);
    }
    visit(source);
  }
  expect(violations, 'Use Select from "@braedonsaunders/appkit-ui".').toEqual([]);
});
