// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {getEditorLang, getEditorUrl, isDesktopApp, openEditorTab} from './editor';

describe('editor utils', () => {
    afterEach(() => {
        localStorage.clear();
        jest.restoreAllMocks();
    });

    it('builds the editor url', () => {
        expect(getEditorUrl('f1', 'de', false)).toBe('/plugins/com.onlyoffice.mattermost/api/editor?file=f1&lang=de&dark=false');
        expect(getEditorUrl('f1', 'en', true, 'a&b')).toBe('/plugins/com.onlyoffice.mattermost/api/editor?file=f1&lang=en&dark=true&action=a%26b');
    });

    it('reads the editor language', () => {
        expect(getEditorLang()).toBe('en');
        localStorage.setItem('onlyoffice_locale', 'fr');
        expect(getEditorLang()).toBe('fr');
    });

    it('detects the desktop app', () => {
        expect(isDesktopApp()).toBe(false);
        jest.spyOn(window.navigator, 'userAgent', 'get').mockReturnValue('Mozilla/5.0 Mattermost/6.4.1 Electron/39.2.0');
        expect(isDesktopApp()).toBe(true);
    });

    it('reports whether the tab opened', () => {
        const openSpy = jest.spyOn(window, 'open').mockReturnValue({} as Window);
        expect(openEditorTab('f1', true)).toBe(true);
        expect(openSpy).toHaveBeenCalledWith('/plugins/com.onlyoffice.mattermost/api/editor?file=f1&lang=en&dark=true', '_blank');

        openSpy.mockReturnValue(null);
        expect(openEditorTab('f1', false)).toBe(false);
    });
});
