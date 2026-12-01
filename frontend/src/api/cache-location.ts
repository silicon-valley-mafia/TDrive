import {
    GetCacheLocation as rawGetCacheLocation,
    SelectCacheLocation as rawSelectCacheLocation,
} from "../../bindings/TDrive/internal/app/app";
import type { CacheLocation } from "../../bindings/TDrive/internal/app/models";
import { invokeBackend } from "./gateway";

export type { CacheLocation };

export function getCacheLocation(): Promise<CacheLocation> {
    return invokeBackend(rawGetCacheLocation);
}

export function selectCacheLocation(): Promise<CacheLocation> {
    return invokeBackend(rawSelectCacheLocation);
}
