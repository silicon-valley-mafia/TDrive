import { beforeEach, describe, it, expect, vi } from "vitest";

// Mock the generated Wails bindings so the gallery API functions can be tested
// without a live backend. Only the names api.ts imports need to exist. The same
// factory answers for every service module the API layer reaches into, so a
// method moving between services does not need its stub moved with it.
const bindings = vi.hoisted(() => ({
    AttachNativeMedia: vi.fn(),
    CloseMedia: vi.fn(),
    CloseNativeMedia: vi.fn(),
    GetFolderContents: vi.fn(),
    GetFileList: vi.fn(),
    GetMediaStats: vi.fn(),
    ImportURLToDriveFS: vi.fn(),
    ImportURLMediaToDriveFS: vi.fn(),
    URLImportTools: vi.fn(),
    DownloadURLImportTools: vi.fn(),
    AbortBrowserFileImport: vi.fn(),
    BeginBrowserFileImport: vi.fn(),
    ImportBrowserFileToDriveFS: vi.fn(),
    WriteBrowserFileImportChunk: vi.fn(),
    BeginURLImportBatch: vi.fn(),
    EndURLImportBatch: vi.fn(),
    ResolveURLImports: vi.fn(),
    BeginURLImportPreflight: vi.fn(),
    EndURLImportPreflight: vi.fn(),
    HideNativeSeekThumbnail: vi.fn(),
    MountDrive: vi.fn(),
    MountDrives: vi.fn(),
    MountStatus: vi.fn(),
    MoveNativeSeekThumbnail: vi.fn(),
    NativeMediaCommand: vi.fn(),
    OpenMedia: vi.fn(),
    OpenNativeMedia: vi.fn(),
    OpenOriginalImage: vi.fn(),
    OpenStream: vi.fn(),
    ResizeNativeMedia: vi.fn(),
    Search: vi.fn(),
    ShowNativeSeekThumbnail: vi.fn(),
    UnmountDrive: vi.fn(),
    UpdateMediaPlayback: vi.fn(),
}));
vi.mock("../bindings/TDrive/internal/app/app", () => bindings);
vi.mock("../bindings/TDrive/internal/app/mediaservice", () => bindings);

import {
    attachNativeMedia,
    closeMedia,
    closeNativeMedia,
    getMediaStats,
    hideNativeSeekThumbnail,
    moveNativeSeekThumbnail,
    nativeMediaCommand,
    openMedia,
    openNativeMedia,
    openOriginalImage,
    openStream,
    resizeNativeMedia,
    showNativeSeekThumbnail,
    updateMediaPlayback,
    beginURLImportPreflight,
    endURLImportPreflight,
    resolveURLImports,
} from "./api";
import { downloadURLImportTools, importURLMediaToDriveFs, urlImportTools } from "./api/files";
import {
    AttachNativeMedia,
    CloseMedia,
    CloseNativeMedia,
    GetMediaStats,
    HideNativeSeekThumbnail,
    MoveNativeSeekThumbnail,
    NativeMediaCommand,
    OpenMedia,
    OpenNativeMedia,
    OpenOriginalImage,
    OpenStream,
    ResizeNativeMedia,
    ShowNativeSeekThumbnail,
    UpdateMediaPlayback,
} from "../bindings/TDrive/internal/app/mediaservice";

beforeEach(() => {
    vi.clearAllMocks();
});

function mockBackendResult<T>(mock: { mockResolvedValue(value: T): unknown }, value: unknown): void {
    mock.mockResolvedValue(value as T);
}

describe("URL import preflight API", () => {
    it("creates, resolves within, and ends the independent review session", async () => {
        mockBackendResult(bindings.BeginURLImportPreflight, "review-preflight-1");
        mockBackendResult(bindings.ResolveURLImports, [{
            url: "https://cdn.test/clip.mp4",
            state: "valid",
            name: "clip.mp4",
            content_type: "video/mp4",
            size: 1024,
        }]);
        mockBackendResult(bindings.EndURLImportPreflight, undefined);

        await expect(beginURLImportPreflight()).resolves.toBe("review-preflight-1");
        await expect(resolveURLImports(["https://cdn.test/clip.mp4"], 17, "review-preflight-1"))
            .resolves.toEqual([{
                url: "https://cdn.test/clip.mp4",
                state: "valid",
                name: "clip.mp4",
                content_type: "video/mp4",
                size: 1024,
            }]);
        await expect(endURLImportPreflight("review-preflight-1")).resolves.toBeUndefined();

        expect(bindings.BeginURLImportPreflight).toHaveBeenCalledOnce();
        expect(bindings.ResolveURLImports).toHaveBeenCalledWith(
            ["https://cdn.test/clip.mp4"], 17, "review-preflight-1",
        );
        expect(bindings.EndURLImportPreflight).toHaveBeenCalledWith("review-preflight-1");
    });

    it("normalizes platform media, drops malformed entries, and downgrades empty platform pages", async () => {
        mockBackendResult(bindings.ResolveURLImports, [
            {
                url: "https://x.com/a/status/1", state: "platform", name: "", content_type: "", size: -1,
                platform: "x",
                media: [
                    {
                        id: "x-1", kind: "video", title: "clip", name: "a-1-1.mp4", duration_seconds: 4.5,
                        width: 720, height: 1280, default_variant: "missing",
                        variants: [
                            { id: "mp4-hi", label: "1280p MP4", container: "mp4", width: 720, height: 1280, size: -1, bitrate: 2176000, audio_only: false, requires_processing: false, available: true, owner: "go-http" },
                            { id: "bad-owner", label: "bad", owner: "curl", available: true },
                        ],
                    },
                    { id: "x-2", kind: "hologram", variants: [] },
                ],
            },
            { url: "https://x.com/a/status/2", state: "platform", name: "", content_type: "", size: -1, platform: "x", media: [] },
            { url: "https://youtu.be/abc", state: "tool-missing", name: "", content_type: "", size: -1, platform: "youtube", message: "Install yt-dlp" },
        ]);
        const results = await resolveURLImports([
            "https://x.com/a/status/1", "https://x.com/a/status/2", "https://youtu.be/abc",
        ], 3, "review");
        expect(results[0]).toEqual({
            url: "https://x.com/a/status/1", state: "platform", name: "", content_type: "", size: -1, platform: "x",
            media: [{
                id: "x-1", kind: "video", title: "clip", name: "a-1-1.mp4", durationSeconds: 4.5, width: 720, height: 1280,
                defaultVariant: "mp4-hi",
                variants: [{
                    id: "mp4-hi", label: "1280p MP4", container: "mp4", width: 720, height: 1280, size: -1, bitrate: 2176000,
                    audioOnly: false, requiresProcessing: false, available: true, owner: "go-http",
                }],
            }],
        });
        expect(results[1]).toMatchObject({ state: "unavailable", message: "No downloadable media was found." });
        expect(results[2]).toMatchObject({ state: "tool-missing", platform: "youtube", message: "Install yt-dlp" });
    });

    it("imports a selected platform media variant and reports helper tools", async () => {
        mockBackendResult(bindings.ImportURLMediaToDriveFS, { result: { ok: true }, files: [{ name: "clip.mp4", size: 10 }], failures: [] });
        await importURLMediaToDriveFs("https://x.com/a/status/1", "x-1", "mp4-hi", "root", true, 3, "batch-1");
        expect(bindings.ImportURLMediaToDriveFS).toHaveBeenCalledWith("https://x.com/a/status/1", "x-1", "mp4-hi", "root", true, 3, "batch-1");

        mockBackendResult(bindings.URLImportTools, [
            { name: "yt-dlp", available: true, version: "2026.11.01", purpose: "YouTube and fallback resolution", path: "C:\\Tools\\yt-dlp.exe", source: "path" },
            { name: "", available: true },
        ]);
        await expect(urlImportTools()).resolves.toEqual([
            { name: "yt-dlp", available: true, version: "2026.11.01", purpose: "YouTube and fallback resolution", path: "C:\\Tools\\yt-dlp.exe", source: "path", message: "" },
        ]);

        mockBackendResult(bindings.DownloadURLImportTools, [
            { name: "aria2c", available: true, version: "aria2 version 1.37.0", purpose: "Faster downloads", path: "C:\\TDrive\\tools\\aria2c.exe", source: "downloaded" },
            { name: "ffmpeg", available: false, version: "", purpose: "Merge streams", path: "", source: "", message: "Could not download: HTTP 503" },
        ]);
        await expect(downloadURLImportTools()).resolves.toEqual([
            { name: "aria2c", available: true, version: "aria2 version 1.37.0", purpose: "Faster downloads", path: "C:\\TDrive\\tools\\aria2c.exe", source: "downloaded", message: "" },
            { name: "ffmpeg", available: false, version: "", purpose: "Merge streams", path: "", source: "", message: "Could not download: HTTP 503" },
        ]);
    });
});

describe("native media API boundary", () => {
    const nativeSessionToken = "native-session-id";
    const attachSessionToken = "attach-session-id";
    const playerStateToken = "player-state-id";

    it("normalizes native open results and fills the initial state token", async () => {
        mockBackendResult(vi.mocked(OpenNativeMedia), {
            token: nativeSessionToken,
            thumbnail_url: `http://127.0.0.1/thumb/${nativeSessionToken}/10`,
            html_controls: true,
            presentation: "standalone",
            name: "movie.mkv",
            initial_state: {
                sequence: 3,
                status: "playing",
                paused: false,
                current_time: 12,
            },
            info: {
                channel_id: 7,
                file_id: 42,
                revision: 2,
                name: "movie.mkv",
                stored_size: 2048,
                plaintext_size: 4096,
                encrypted: true,
                multipart: true,
                protected: true,
            },
        });

        await expect(openNativeMedia(42, { x: 1, y: 2, width: 640, height: 360 })).resolves.toEqual({
            token: nativeSessionToken,
            thumbnailUrl: `http://127.0.0.1/thumb/${nativeSessionToken}/10`,
            htmlControls: true,
            presentation: "standalone",
            name: "movie.mkv",
            initialState: {
                token: nativeSessionToken,
                sequence: 3,
                status: "playing",
                paused: false,
                current_time: 12,
            },
            info: {
                channelId: 7,
                fileId: 42,
                revision: 2,
                name: "movie.mkv",
                storedSize: 2048,
                plaintextSize: 4096,
                encrypted: true,
                multipart: true,
                protected: true,
            },
        });
    });

    it("does not expose malformed native initial state payloads", async () => {
        mockBackendResult(vi.mocked(OpenNativeMedia), {
            token: nativeSessionToken,
            presentation: "embedded",
            initial_state: "not an object",
        });

        await expect(openNativeMedia(42, { x: 0, y: 0, width: 640, height: 360 })).resolves.toMatchObject({
            token: nativeSessionToken,
            presentation: "embedded",
            initialState: null,
            info: { protected: false },
        });
    });

    it("does not call native commands or close with empty tokens", async () => {
        await nativeMediaCommand("", ["set", "pause", "yes"]);
        await closeNativeMedia("");

        expect(NativeMediaCommand).not.toHaveBeenCalled();
        expect(CloseNativeMedia).not.toHaveBeenCalled();
    });

    it("rejects attach without a session token", async () => {
        await expect(attachNativeMedia("", { x: 0, y: 0, width: 640, height: 360 }))
            .rejects.toThrow("Media session is required");
        expect(AttachNativeMedia).not.toHaveBeenCalled();
    });

    it("normalizes attach results and preserves an authoritative state token", async () => {
        mockBackendResult(vi.mocked(AttachNativeMedia), {
            token: attachSessionToken,
            presentation: "unexpected",
            initial_state: { token: playerStateToken, status: "paused" },
            info: { name: "clip.avi" },
        });

        await expect(attachNativeMedia(attachSessionToken, { x: 4, y: 8, width: 320, height: 180 }))
            .resolves.toMatchObject({
                token: attachSessionToken,
                presentation: "embedded",
                initialState: { token: playerStateToken, status: "paused" },
                info: { name: "clip.avi" },
            });
    });

    it("forwards non-empty lifecycle and seek-overlay calls exactly once", async () => {
        const rect = { x: 10, y: 20, width: 192, height: 108 };

        await resizeNativeMedia("token", rect);
        await nativeMediaCommand("token", ["set", "pause", "yes"]);
        await showNativeSeekThumbnail("token", "YWJj", rect);
        await moveNativeSeekThumbnail("token", rect);
        await hideNativeSeekThumbnail("token");
        await closeNativeMedia("token");

        expect(ResizeNativeMedia).toHaveBeenCalledWith("token", rect);
        expect(NativeMediaCommand).toHaveBeenCalledWith("token", ["set", "pause", "yes"]);
        expect(ShowNativeSeekThumbnail).toHaveBeenCalledWith("token", "YWJj", rect);
        expect(MoveNativeSeekThumbnail).toHaveBeenCalledWith("token", rect);
        expect(HideNativeSeekThumbnail).toHaveBeenCalledWith("token");
        expect(CloseNativeMedia).toHaveBeenCalledWith("token");
    });

    it("drops incomplete lifecycle and seek-overlay calls", async () => {
        const rect = { x: 0, y: 0, width: 192, height: 108 };

        await resizeNativeMedia("", rect);
        await nativeMediaCommand("token", []);
        await showNativeSeekThumbnail("token", "", rect);
        await moveNativeSeekThumbnail("", rect);
        await hideNativeSeekThumbnail("");

        expect(ResizeNativeMedia).not.toHaveBeenCalled();
        expect(NativeMediaCommand).not.toHaveBeenCalled();
        expect(ShowNativeSeekThumbnail).not.toHaveBeenCalled();
        expect(MoveNativeSeekThumbnail).not.toHaveBeenCalled();
        expect(HideNativeSeekThumbnail).not.toHaveBeenCalled();
    });
});

describe("loopback media API boundary", () => {
    const loopbackSessionToken = "loopback-session-id";
    const opened = {
        token: loopbackSessionToken,
        url: `http://127.0.0.1/media/${loopbackSessionToken}`,
        thumbnail_url: `http://127.0.0.1/thumb/${loopbackSessionToken}`,
        name: "movie.mkv",
        kind: "video",
        mime_type: "video/x-matroska",
        supports_range: true,
        info: {
            channel_id: 5,
            file_id: 9,
            revision: 3,
            stored_size: 100,
            plaintext_size: 80,
            encrypted: true,
            multipart: false,
        },
    };

    it("normalizes stream opens and an immutable original-image open", async () => {
        mockBackendResult(vi.mocked(OpenMedia), opened);
        mockBackendResult(vi.mocked(OpenStream), opened);
        mockBackendResult(vi.mocked(OpenOriginalImage), { ...opened, kind: 'image' });

        const expected = expect.objectContaining({
            token: loopbackSessionToken,
            thumbnailUrl: opened.thumbnail_url,
            mimeType: "video/x-matroska",
            supportsRange: true,
            info: expect.objectContaining({ channelId: 5, fileId: 9, encrypted: true }),
        });
        await expect(openMedia(9)).resolves.toEqual(expected);
        await expect(openStream(9)).resolves.toEqual(expected);
        await expect(openOriginalImage(9, 3)).resolves.toEqual(expect.objectContaining({ kind: 'image', token: loopbackSessionToken }));
        expect(OpenOriginalImage).toHaveBeenCalledWith(9, 3);
    });

    it("marks resized image sessions while older original responses default to original quality", async () => {
        mockBackendResult(vi.mocked(OpenOriginalImage), { ...opened, kind: 'image', image_preview: true });
        await expect(openOriginalImage(9, 3)).resolves.toEqual(expect.objectContaining({ imagePreview: true }));

        mockBackendResult(vi.mocked(OpenOriginalImage), { ...opened, kind: 'image' });
        await expect(openOriginalImage(9, 3)).resolves.toEqual(expect.objectContaining({ imagePreview: false }));
    });

    it("closes and updates only active media sessions", async () => {
        await closeMedia("");
        await updateMediaPlayback({ token: "", currentTime: 1, duration: 2, bufferAhead: 3 });
        expect(CloseMedia).not.toHaveBeenCalled();
        expect(UpdateMediaPlayback).not.toHaveBeenCalled();

        await closeMedia(loopbackSessionToken);
        await updateMediaPlayback({ token: loopbackSessionToken, currentTime: 1, duration: 2, bufferAhead: 3 });
        expect(CloseMedia).toHaveBeenCalledWith(loopbackSessionToken);
        expect(UpdateMediaPlayback).toHaveBeenCalledWith({
            token: loopbackSessionToken,
            current_time: 1,
            duration: 2,
            buffer_ahead: 3,
        });
    });

    it("passes playback rate and discontinuity only to the local media service", async () => {
        await updateMediaPlayback({ token: loopbackSessionToken, currentTime: 1, duration: 2, bufferAhead: 3, playbackRate: 2, playbackEpoch: 7 });
        expect(UpdateMediaPlayback).toHaveBeenCalledWith({
            token: loopbackSessionToken,
            current_time: 1,
            duration: 2,
            buffer_ahead: 3,
            playback_rate: 2,
            playback_epoch: 7,
        });
    });

    it("returns safe zero stats without a token and maps backend stats with one", async () => {
        await expect(getMediaStats("")).resolves.toEqual({
            playback: { bytesPerSecond: 0, recentFloodWait: false, lastFloodWaitSeconds: 0 },
            thumbnails: { bytesPerSecond: 0, recentFloodWait: false, lastFloodWaitSeconds: 0 },
        });
        expect(GetMediaStats).not.toHaveBeenCalled();

        mockBackendResult(vi.mocked(GetMediaStats), {
            playback: { bytes_per_second: 2048, recent_flood_wait: true, last_flood_wait_seconds: 4 },
            thumbnails: { bytes_per_second: 512, recent_flood_wait: false, last_flood_wait_seconds: 0 },
        });
        await expect(getMediaStats(loopbackSessionToken)).resolves.toEqual({
            playback: { bytesPerSecond: 2048, recentFloodWait: true, lastFloodWaitSeconds: 4 },
            thumbnails: { bytesPerSecond: 512, recentFloodWait: false, lastFloodWaitSeconds: 0 },
        });
    });
});
