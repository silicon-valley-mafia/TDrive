import { beforeEach, describe, expect, it, vi } from "vitest";

const bindings = vi.hoisted(() => ({
    ResolveURLImports: vi.fn(),
    ResolveArchiveItem: vi.fn(),
    ImportArchiveFileToDriveFS: vi.fn(),
    CreateImportFolderForDrive: vi.fn(),
    BeginURLImportBatch: vi.fn(),
    BeginURLImportBatchFor: vi.fn(),
    EndURLImportBatch: vi.fn(),
    ImportURLToDriveFS: vi.fn(),
    BeginBrowserFileImport: vi.fn(),
    WriteBrowserFileImportChunk: vi.fn(),
    ImportBrowserFileToDriveFS: vi.fn(),
    AbortBrowserFileImport: vi.fn(),
}));
vi.mock("../bindings/TDrive/internal/app/app", () => bindings);

import {
    beginURLImportBatchFor,
    createImportFolderForDrive,
    importArchiveFileToDriveFs,
    normalizeURLImportArchive,
    resolveArchiveItem,
    resolveURLImports,
} from "./api/files";

const rawItem = {
    identifier: "lectures",
    kind: "item",
    title: "Lectures",
    manifest_version: "abc",
    entries: [
        { path: "Docs/book.pdf", display_path: "Docs/book.pdf", size: 10, md5: "0123456789abcdef0123456789abcdef", group: "original", format: "Text PDF" },
        { path: "../escape", display_path: "../escape", size: 1, group: "original" },
        { path: "odd", display_path: "odd", size: "12", group: "bogus" },
        { path: "Docs/book.pdf", display_path: "Docs/dupe.pdf", size: 1, group: "original" },
        { path: "x.bin", display_path: "x.bin", size: -5, md5: "NOT-MD5", group: "unclassified", warnings: ["Size is not listed.", 3] },
    ],
    preselect: "../x",
    warnings: ["2 files with unsafe paths were skipped."],
};

describe("Internet Archive API normalization", () => {
    beforeEach(() => vi.clearAllMocks());

    it("keeps only safe, well-formed entries and never invents sizes", () => {
        const archive = normalizeURLImportArchive(rawItem);
        expect(archive?.entries.map((entry) => entry.path)).toEqual(["Docs/book.pdf", "x.bin"]);
        expect(archive?.entries[1]).toMatchObject({ size: -1, md5: "", warnings: ["Size is not listed."] });
        expect(archive?.preselect).toBe("");
        expect(normalizeURLImportArchive({ ...rawItem, identifier: "../evil" })).toBeNull();
        expect(normalizeURLImportArchive({ ...rawItem, entries: [] })).toBeNull();
    });

    it("turns an archive preflight without usable files into unavailable", async () => {
        bindings.ResolveURLImports.mockResolvedValue([
            { url: "a", state: "archive", size: -1, name: "Lectures", archive: rawItem },
            { url: "b", state: "archive", size: -1, name: "Empty", archive: { identifier: "empty", kind: "item", entries: [] } },
        ]);
        const [good, bad] = await resolveURLImports(["a", "b"], 1, "p");
        expect(good.state).toBe("archive");
        expect(good.archive?.entries).toHaveLength(2);
        expect(bad.state).toBe("unavailable");
        expect(bad.message).toBeTruthy();
    });

    it("lists collection members and calls the archive bindings with every argument", async () => {
        bindings.ResolveArchiveItem.mockResolvedValue(rawItem);
        await expect(resolveArchiveItem("lectures", 3, "pre")).resolves.toMatchObject({ identifier: "lectures", kind: "item" });
        expect(bindings.ResolveArchiveItem).toHaveBeenCalledWith("lectures", 3, "pre");

        bindings.ImportArchiveFileToDriveFS.mockResolvedValue({ result: { ok: true }, files: [{ name: "book.pdf", size: 10 }], failures: [] });
        await importArchiveFileToDriveFs("lectures", "Docs/book.pdf", 10, "0123456789abcdef0123456789abcdef", "book.pdf", "folder-1", false, 3, "batch");
        expect(bindings.ImportArchiveFileToDriveFS).toHaveBeenCalledWith(
            "lectures", "Docs/book.pdf", 10, "0123456789abcdef0123456789abcdef", "book.pdf", "folder-1", false, 3, "batch",
        );

        bindings.CreateImportFolderForDrive.mockResolvedValue({ id: "folder-2", name: "Docs (2)", parent_id: "root" });
        await expect(createImportFolderForDrive("Docs", "root", 3)).resolves.toMatchObject({ id: "folder-2", name: "Docs (2)" });
    });

    it("uses the ordinary batch for small imports and a sized batch for large ones", async () => {
        bindings.BeginURLImportBatch.mockResolvedValue("small");
        bindings.BeginURLImportBatchFor.mockResolvedValue("large");
        await expect(beginURLImportBatchFor(5)).resolves.toBe("small");
        await expect(beginURLImportBatchFor(400)).resolves.toBe("large");
        expect(bindings.BeginURLImportBatchFor).toHaveBeenCalledWith(400);
    });
});
