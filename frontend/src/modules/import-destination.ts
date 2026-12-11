import { getFolderContents } from '../api';
import type { ImportDestinationChoice, ImportDestinationEntry } from '../ui/modals/url-import-modal-store';

/** Sub-folders of `parentID` in the open drive, by name, for the import destination picker. */
export async function listImportDestinationFolders(parentID: string): Promise<ImportDestinationEntry[]> {
    const contents = await getFolderContents(parentID);
    return contents.folders
        .map((folder) => ({ id: String(folder.id), name: folder.name || 'Folder' }))
        .sort((left, right) => left.name.localeCompare(right.name, undefined, { numeric: true, sensitivity: 'base' }));
}

/**
 * The picker's starting point. The open folder's breadcrumb is used when it
 * still names `parentID`; otherwise (the view moved on while a drop was being
 * staged) the folder is shown on its own so the import still targets it.
 */
export function initialImportDestination(
    driveTitle: string,
    parentID: string,
    folderPath: ReadonlyArray<{ id: string; name: string }>,
): ImportDestinationChoice {
    const path = folderPath.map((entry) => ({ id: String(entry.id), name: entry.name }));
    const last = path[path.length - 1]?.id ?? '';
    if (last === parentID) return { driveTitle, parentID, path };
    return { driveTitle, parentID, path: parentID ? [{ id: parentID, name: 'Selected folder' }] : [] };
}
