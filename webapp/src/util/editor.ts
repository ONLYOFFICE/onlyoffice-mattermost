// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 *
 * (c) Copyright Ascensio System SIA 2026
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 */

import {ONLYOFFICE_PLUGIN_API} from 'util/const';

export function getEditorLang(): string {
    return localStorage.getItem('onlyoffice_locale') || 'en';
}

export function getEditorUrl(fileId: string, lang: string, dark: boolean, actionLink?: string | null): string {
    const action = actionLink ? `&action=${encodeURIComponent(actionLink)}` : '';
    return `${ONLYOFFICE_PLUGIN_API}/editor?file=${fileId}&lang=${lang}&dark=${dark}${action}`;
}

// Same check as the Mattermost webapp's isDesktopApp().
export function isDesktopApp(): boolean {
    const userAgent = window.navigator.userAgent;
    return userAgent.includes('Mattermost') && userAgent.includes('Electron');
}

// Opens the editor page in a new browser tab. Returns false when the browser blocked the tab,
// so the caller can fall back to the in-window editor. The desktop app opens plugin pages in
// its own popup window and gives the page no window handle, so a null handle is not a failure there.
// The tab keeps window.opener: the editor page uses it to close the tab when the editor is closed.
export function openEditorTab(fileId: string, dark: boolean): boolean {
    const tab = window.open(getEditorUrl(fileId, getEditorLang(), dark), '_blank');
    return Boolean(tab) || isDesktopApp();
}
