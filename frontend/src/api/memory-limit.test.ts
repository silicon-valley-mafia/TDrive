import { describe, expect, it, vi } from 'vitest';

const bindings = vi.hoisted(() => ({
    GetMemoryLimit: vi.fn(),
    SetMemoryLimit: vi.fn(),
}));

vi.mock('../../bindings/TDrive/internal/app/app', () => bindings);

import { getMemoryLimit, normalizeMemoryLimit, setMemoryLimit } from './memory-limit';

describe('memory limit API adapter', () => {
    it('normalizes Wails snake_case fields into the frontend view model', () => {
        expect(normalizeMemoryLimit({
            preference: { mode: 'custom', custom_mib: 256 },
            physical_mib: 8192,
            effective_mib: 256,
            max_mib: 1228,
            minimum_custom_mib: 128,
            mobile: false,
            ram_known: true,
            reason: 'Custom: 256 MiB',
        })).toEqual({
            preference: { mode: 'custom', customMiB: 256 },
            physicalMiB: 8192,
            effectiveMiB: 256,
            maxMiB: 1228,
            minimumCustomMiB: 128,
            mobile: false,
            ramKnown: true,
            reason: 'Custom: 256 MiB',
        });
    });

    it('maps customMiB to custom_mib when saving', async () => {
        bindings.SetMemoryLimit.mockResolvedValue({
            preference: { mode: 'custom', custom_mib: 256 },
            physical_mib: 8192,
            effective_mib: 256,
            max_mib: 1228,
            minimum_custom_mib: 128,
            mobile: false,
            ram_known: true,
            reason: 'Custom: 256 MiB',
        });

        await setMemoryLimit({ mode: 'custom', customMiB: 256 });

        expect(bindings.SetMemoryLimit).toHaveBeenCalledWith({
            mode: 'custom',
            custom_mib: 256,
        });
    });

    it('loads and normalizes the persisted preference', async () => {
        bindings.GetMemoryLimit.mockResolvedValue({
            preference: { mode: 'auto', custom_mib: 0 },
            physical_mib: 8192,
            effective_mib: 819,
            max_mib: 1228,
            minimum_custom_mib: 128,
            mobile: false,
            ram_known: true,
            reason: 'Auto: 819 MiB',
        });

        await expect(getMemoryLimit()).resolves.toMatchObject({
            preference: { mode: 'auto', customMiB: 0 },
            effectiveMiB: 819,
            maxMiB: 1228,
        });
    });
});
