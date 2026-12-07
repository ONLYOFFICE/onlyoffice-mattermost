// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {setPluginConfig} from 'util/file';

import {
    CLOSE_CONVERTER_MODAL,
    CLOSE_EDITOR_MODAL,
    CLOSE_MANAGER_MODAL,
    CLOSE_PERMISSIONS_MODAL,
    OPEN_CONVERTER_MODAL,
    OPEN_EDITOR_MODAL,
    OPEN_MANAGER_MODAL,
    OPEN_PERMISSIONS_MODAL,
    UPDATE_HEALTH_STATUS,
} from './types';

import {
    closeConverter,
    closeEditor,
    closeManager,
    closePermissions,
    openConverter,
    launchEditor,
    openEditor,
    openManager,
    openPermissions,
    updateHealthStatus,
} from './index';

describe('redux actions', () => {
    const fileInfo = {id: 'file-1'} as any;
    const dispatch = jest.fn();

    beforeEach(() => {
        dispatch.mockClear();
    });

    it.each([
        [openEditor, OPEN_EDITOR_MODAL, fileInfo],
        [openConverter, OPEN_CONVERTER_MODAL, fileInfo],
        [openPermissions, OPEN_PERMISSIONS_MODAL, fileInfo],
    ])('%p dispatches open with payload', (action, type, payload) => {
        action(payload)(dispatch);
        expect(dispatch).toHaveBeenCalledWith({type, payload});
    });

    it.each([
        [closeEditor, CLOSE_EDITOR_MODAL],
        [closeConverter, CLOSE_CONVERTER_MODAL],
        [closePermissions, CLOSE_PERMISSIONS_MODAL],
        [closeManager, CLOSE_MANAGER_MODAL],
        [openManager, OPEN_MANAGER_MODAL],
    ])('%p dispatches expected type', (action, type) => {
        action()(dispatch);
        expect(dispatch).toHaveBeenCalledWith({type});
    });

    it('updateHealthStatus dispatches payload', () => {
        updateHealthStatus(false)(dispatch);
        expect(dispatch).toHaveBeenCalledWith({
            type: UPDATE_HEALTH_STATUS,
            payload: false,
        });
    });

    describe('launchEditor', () => {
        let openSpy: jest.SpyInstance;

        beforeEach(() => {
            openSpy = jest.spyOn(window, 'open');
        });

        afterEach(() => {
            openSpy.mockRestore();
            setPluginConfig(null as any);
            jest.restoreAllMocks();
        });

        it('opens the in-window editor by default', () => {
            setPluginConfig({formats: ['docx']} as any);
            launchEditor(fileInfo, 'light')(dispatch);
            expect(openSpy).not.toHaveBeenCalled();
            expect(dispatch).toHaveBeenCalledWith({type: OPEN_EDITOR_MODAL, payload: fileInfo});
        });

        it('opens a new tab when enabled', () => {
            setPluginConfig({formats: ['docx'], openEditorInNewTab: true} as any);
            openSpy.mockReturnValue({} as Window);
            launchEditor(fileInfo, 'dark')(dispatch);
            expect(openSpy).toHaveBeenCalledWith(
                '/plugins/com.onlyoffice.mattermost/api/editor?file=file-1&lang=en&dark=true',
                '_blank',
            );
            expect(dispatch).not.toHaveBeenCalled();
        });

        it('falls back to the in-window editor when the tab is blocked', () => {
            setPluginConfig({formats: ['docx'], openEditorInNewTab: true} as any);
            openSpy.mockReturnValue(null);
            launchEditor(fileInfo, 'light')(dispatch);
            expect(openSpy).toHaveBeenCalled();
            expect(dispatch).toHaveBeenCalledWith({type: OPEN_EDITOR_MODAL, payload: fileInfo});
        });

        it('does not fall back in the desktop app, which opens its own window', () => {
            setPluginConfig({formats: ['docx'], openEditorInNewTab: true} as any);
            openSpy.mockReturnValue(null);
            jest.spyOn(window.navigator, 'userAgent', 'get').mockReturnValue('Mozilla/5.0 Mattermost/6.4.1 Chrome/142.0 Electron/39.2.0 Safari/537.36');
            launchEditor(fileInfo, 'light')(dispatch);
            expect(openSpy).toHaveBeenCalled();
            expect(dispatch).not.toHaveBeenCalled();
        });
    });
});
